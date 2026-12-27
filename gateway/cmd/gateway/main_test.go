package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"sleepplanner/gateway/internal/db"
	"sleepplanner/gateway/internal/store"
)

// TestMain lets G16 run this test binary as the gateway itself. Otherwise it
// clears every gateway setting first: `make` exports the person's .env, and a
// test must not pass or fail on their values (plans/fix-loadmail-env.md).
func TestMain(m *testing.M) {
	if os.Getenv("GATEWAY_TEST_MAIN") == "1" {
		main()
		os.Exit(0)
	}
	for _, n := range configEnv {
		if err := os.Unsetenv(n); err != nil {
			fmt.Fprintf(os.Stderr, "unset %s: %v\n", n, err)
			os.Exit(1)
		}
	}
	os.Exit(m.Run())
}

// G14 (plans/api-auth.md): HTTP_ADDR unset → the gateway listens on 127.0.0.1:8080.
func TestListenDefault(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://unused")
	t.Setenv("TOKEN_ENC_KEY", "")
	t.Setenv("HTTP_ADDR", "")
	c, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if c.httpAddr != "127.0.0.1:8080" {
		t.Errorf("HTTP_ADDR unset: httpAddr = %q, want 127.0.0.1:8080", c.httpAddr)
	}
	t.Setenv("HTTP_ADDR", ":9000")
	if c, err = loadConfig(); err != nil {
		t.Fatal(err)
	}
	if c.httpAddr != ":9000" {
		t.Errorf("HTTP_ADDR=:9000: httpAddr = %q, want :9000", c.httpAddr)
	}
}

// configEnv is every setting this package's non-test code reads. A new setting
// goes here, or TestConfigEnvCleared fails. Never TEST_DATABASE_URL or
// GATEWAY_TEST_MAIN: the tests need them.
var configEnv = []string{
	// main.go, os.Getenv
	"DATABASE_URL", "MIGRATE_ON_START", "OURA_SCHEDULER", "GCAL_SCHEDULER",
	"TOKEN_ENC_KEY", "CORS_ORIGINS", "WEB_APP_URL", "OURA_CLIENT_ID",
	"OURA_CLIENT_SECRET", "OURA_USE_SANDBOX", "GCAL_CLIENT_ID",
	"GCAL_CLIENT_SECRET", "LOG_LEVEL", "PLAN_AT_LOCAL",
	// main.go, envOr
	"HTTP_ADDR", "MIGRATIONS_DIR", "OURA_REDIRECT_URL", "OURA_AUTH_URL",
	"OURA_API_URL", "GCAL_REDIRECT_URL", "GCAL_AUTH_URL", "GCAL_TOKEN_URL",
	"GCAL_API_URL", "DEMO_SNAPSHOT",
	// mail_config.go
	"SMTP_HOST", "SMTP_PORT", "SMTP_USERNAME", "SMTP_PASSWORD", "SMTP_FROM",
	// main.go, os.Getenv (plans/public-api.md)
	"PUBLIC_URL", "TRUSTED_PROXIES", "SIGNUP",
	// main.go, os.Getenv (plans/public-web.md)
	"WEB_DIR",
}

// G3 (plans/fix-loadmail-env.md): configEnv names every setting the package
// reads, never one the tests need, and TestMain has cleared each of them.
func TestConfigEnvCleared(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	read := regexp.MustCompile(`(?:os\.Getenv|os\.LookupEnv|envOr)\("([A-Z0-9_]+)"`)
	in := map[string]bool{}
	for _, n := range configEnv {
		in[n] = true
	}
	found := map[string]bool{}
	var missing []string
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range read.FindAllStringSubmatch(string(src), -1) {
			if !found[m[1]] && !in[m[1]] {
				missing = append(missing, m[1])
			}
			found[m[1]] = true
		}
	}
	if len(found) == 0 {
		t.Fatal("found no setting reads in the package's non-test files")
	}
	if len(missing) > 0 {
		t.Errorf("%d settings read but not in configEnv: %v", len(missing), missing)
	}
	for _, n := range []string{"TEST_DATABASE_URL", "GATEWAY_TEST_MAIN"} {
		if in[n] {
			t.Errorf("configEnv holds %s, which the tests need", n)
		}
	}
	for _, n := range configEnv {
		if _, ok := os.LookupEnv(n); ok {
			t.Errorf("%s is set when tests run; TestMain should have cleared it", n)
		}
	}
}

// G4 (plans/fix-loadmail-env.md): the config tests pass with bad settings in
// the outer environment, as `make` exports them from .env. The values are fake.
func TestConfigEnvIgnoresOuterEnv(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.v", "-test.count=1",
		"-test.run", "^(TestLoadMail|TestListenDefault|TestCORSOriginsConfig)$")
	cmd.Env = append(os.Environ(), "GATEWAY_TEST_MAIN=", "CORS_ORIGINS=*",
		"WEB_APP_URL=http://127.0.0.1:5173", "TOKEN_ENC_KEY=not-base64", "HTTP_ADDR=:1")
	out, err := cmd.CombinedOutput()
	code := 0
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit):
		code = exit.ExitCode()
	default:
		t.Fatalf("run test binary: %v", err)
	}
	fails, passes := strings.Count(string(out), "--- FAIL:"), strings.Count(string(out), "--- PASS:")
	if code != 0 || fails != 0 || passes != 3 {
		t.Errorf("child run: exit %d, %d FAIL, %d PASS; want exit 0, 0 FAIL, 3 PASS\n%s", code, fails, passes, out)
	}
}

// runGateway runs the gateway's main in a child process with env added.
func runGateway(t *testing.T, env []string, args ...string) (code int, stdout, stderr []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], args...)
	cmd.Env = append(append(os.Environ(), "GATEWAY_TEST_MAIN=1", "TOKEN_ENC_KEY="), env...)
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit):
		code = exit.ExitCode()
	default:
		t.Fatalf("run gateway %v: %v", args, err)
	}
	return code, o.Bytes(), e.Bytes()
}

// checkCLIFailure: exit 1, nothing on stdout, one "gateway: " line on stderr.
func checkCLIFailure(t *testing.T, what string, code int, stdout, stderr []byte) {
	t.Helper()
	if code != 1 {
		t.Errorf("%s: exit %d, want 1", what, code)
	}
	if len(stdout) != 0 {
		t.Errorf("%s: %d bytes on stdout, want 0: %q", what, len(stdout), stdout)
	}
	if bytes.Count(stderr, []byte("\n")) != 1 || !bytes.HasSuffix(stderr, []byte("\n")) || !bytes.HasPrefix(stderr, []byte("gateway: ")) {
		t.Errorf("%s: stderr = %q, want one line starting \"gateway: \"", what, stderr)
	}
}

// G16 (plans/api-auth.md): the real main's user and token commands.
func TestCLIProcess(t *testing.T) {
	testURL := os.Getenv("TEST_DATABASE_URL")
	if testURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database tests")
	}
	dbEnv := "DATABASE_URL=" + testURL

	code, out, errOut := runGateway(t, []string{dbEnv}, "token", "create", "--user", uuid.NewString())
	checkCLIFailure(t, "token create for an unknown user", code, out, errOut)

	code, out, errOut = runGateway(t, []string{"DATABASE_URL="}, "token", "create", "--user", uuid.NewString())
	checkCLIFailure(t, "no DATABASE_URL", code, out, errOut)
	if !bytes.Contains(errOut, []byte("DATABASE_URL")) {
		t.Errorf("no DATABASE_URL: stderr %q does not name DATABASE_URL", errOut)
	}

	code, out, errOut = runGateway(t, []string{dbEnv}, "user", "create", "--name", "g16")
	if id := strings.TrimSuffix(string(out), "\n"); uuid.Validate(id) == nil {
		pool, err := db.Open(context.Background(), testURL)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		t.Cleanup(func() { _ = store.New(pool).Users.Delete(context.Background(), id) })
	}
	if code != 0 || len(out) != 37 || len(errOut) != 0 {
		t.Errorf("user create: exit %d, stdout %d bytes, stderr %d bytes; want 0, 37, 0 (stdout %q, stderr %q)",
			code, len(out), len(errOut), out, errOut)
	}
}

// G5 (plans/public-web.md, D2): the real gateway loads WEB_DIR when it
// serves, and stops on a bad one; the CLI and migrate never open it. No child
// here binds 8080: on homeserver that is the shared LLM.
func TestWebDirProcess(t *testing.T) {
	testURL := os.Getenv("TEST_DATABASE_URL")
	if testURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database tests")
	}
	empty := []string{"DATABASE_URL=" + testURL, "WEB_DIR=" + t.TempDir(), "HTTP_ADDR=127.0.0.1:0", "MIGRATIONS_DIR=../../../db/migrations"}

	// Guard: these commands do not serve the page.
	for _, args := range [][]string{{"user", "list"}, {"migrate"}} {
		if code, out, errOut := runGateway(t, empty, args...); code != 0 {
			t.Errorf("%v with an empty WEB_DIR: exit %d, want 0 (stdout %s, stderr %s)", args, code, out, errOut)
		}
	}

	t.Run("empty folder", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0])
		cmd.Env = append(append(os.Environ(), "GATEWAY_TEST_MAIN=1"), empty...)
		out, err := cmd.Output()
		if ctx.Err() != nil {
			t.Fatal("the gateway was still serving after 20 s, want exit 1")
		}
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 || !bytes.Contains(out, []byte("WEB_DIR")) {
			t.Errorf("err %v, stdout %s; want exit 1 and a line naming WEB_DIR", err, out)
		}
	})

	t.Run("built page", func(t *testing.T) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := ln.Addr().String()
		_ = ln.Close()
		cmd := exec.Command(os.Args[0])
		cmd.Env = append(os.Environ(), "GATEWAY_TEST_MAIN=1", "DATABASE_URL="+testURL, "WEB_DIR="+builtPage(t), "HTTP_ADDR="+addr)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })

		var res *http.Response
		for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
			if res, err = http.Get("http://" + addr + "/"); err == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("the gateway did not answer within 20 s: %v", err)
			}
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		if res.StatusCode != http.StatusOK || string(body) != testPage {
			t.Errorf("GET /: %d %q, want 200 and the page's exact bytes", res.StatusCode, body)
		}
	})
}
