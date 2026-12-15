package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"sleepplanner/gateway/internal/db"
	"sleepplanner/gateway/internal/store"
)

// TestMain lets G16 run this test binary as the gateway itself.
func TestMain(m *testing.M) {
	if os.Getenv("GATEWAY_TEST_MAIN") == "1" {
		main()
		os.Exit(0)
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
