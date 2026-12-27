package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Gates for deploy/ec2 (plans/ec2-stack.md). The files are read by
// compose_test.go's line scanners. The scripts run for real under /bin/bash,
// with stub aws, docker and sleep commands first on PATH that log their
// arguments: no Docker, no network, no AWS.

const ec2Dir = "../../../deploy/ec2/"

func ec2File(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("../../..", rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// G1

func TestEC2Compose(t *testing.T) { reportFile(t, "deploy/ec2/compose.yaml", checkEC2Compose) }

func checkEC2Compose(src string) []string {
	var p []string
	bad := func(format string, a ...any) { p = append(p, fmt.Sprintf(format, a...)) }
	lines := contentLines(src)
	names, blocks := composeServices(lines)
	if got := slices.Sorted(slices.Values(names)); !slices.Equal(got, []string{"db", "gateway", "worker"}) {
		return []string{fmt.Sprintf("services %v, want exactly gateway, worker, db", names)}
	}
	gw, wk, db := blocks["gateway"], blocks["worker"], blocks["db"]

	var ports, volumes []string
	mem, cpu := 0, 0.0
	for _, n := range names {
		b := blocks[n]
		for _, it := range listItems(b, "ports") {
			ports = append(ports, n+" "+it)
		}
		for _, it := range listItems(b, "volumes") {
			volumes = append(volumes, n+" "+it)
		}
		if hasKey(b, "ports") && len(listItems(b, "ports")) == 0 {
			bad("service %s has a ports: this test cannot read", n)
		}
		m, c := values(b, "mem_limit"), values(b, "cpus")
		if len(m) != 1 || len(c) != 1 {
			bad("service %s: mem_limit %q, cpus %q, want one of each", n, m, c)
			continue
		}
		mb, err := strconv.Atoi(strings.TrimSuffix(m[0], "m"))
		if err != nil || !strings.HasSuffix(m[0], "m") {
			bad("service %s: mem_limit %q, want whole megabytes like 256m", n, m[0])
		}
		f, err := strconv.ParseFloat(c[0], 64)
		if err != nil || f <= 0 {
			bad("service %s: cpus %q", n, c[0])
		}
		mem, cpu = mem+mb, cpu+f
		for _, want := range [][2]string{{"driver", "json-file"}, {"max-size", "10m"}, {"max-file", "3"}, {"restart", "unless-stopped"}} {
			if !slices.Equal(values(b, want[0]), []string{want[1]}) {
				bad("service %s: %s %q, want %s", n, want[0], values(b, want[0]), want[1])
			}
		}
	}
	if !slices.Equal(ports, []string{"gateway 127.0.0.1:18471:8080"}) {
		bad("ports %q, want only gateway 127.0.0.1:18471:8080", ports)
	}
	if mem > 1536 || cpu > 2.0 {
		bad("limits add up to %dm and %.1f cpus, want at most 1536m and 2.0", mem, cpu)
	}
	slices.Sort(volumes)
	if !slices.Equal(volumes, []string{
		"db /var/lib/sleep-planner/pg:/var/lib/postgresql/data",
		"gateway /var/lib/sleep-planner/demo:/demo:ro",
	}) {
		bad("volumes %q, want exactly the data folder and the read-only demo folder", volumes)
	}
	for _, l := range lines {
		if l.indent == 0 && l.text == "volumes:" {
			bad("named volumes found, want none")
		}
	}
	for _, s := range []string{"env_file", "network_mode", "privileged", "docker.sock"} {
		if m := mentions(lines, s); len(m) > 0 {
			bad("%s found: %q", s, m)
		}
	}
	if !slices.Contains(values(gw, "target"), "with-web") {
		bad("gateway has no target: with-web")
	}
	for n, b := range map[string][]scanLine{"gateway": gw, "worker": wk} {
		if !waitsForHealthyDB(b) {
			bad("%s does not wait for db to be service_healthy", n)
		}
	}
	if m := mentions(db, "pg_isready"); len(m) != 1 || !strings.Contains(m[0], "-h 127.0.0.1") {
		bad("db healthcheck %q, want pg_isready -h 127.0.0.1", m)
	}
	if m := mentions(gw, "ANTHROPIC"); len(m) > 0 {
		bad("gateway block holds ANTHROPIC: %q", m)
	}
	for _, s := range []string{"SMTP_", "TOKEN_ENC_KEY", "_SECRET"} {
		for n, b := range map[string][]scanLine{"worker": wk, "db": db} {
			if m := mentions(b, s); len(m) > 0 {
				bad("%s block holds %s: %q", n, s, m)
			}
		}
	}
	for _, c := range []struct {
		block      []scanLine
		where, key string
		want       string
	}{
		{gw, "gateway", "SIGNUP", "${SIGNUP:-invite}"},
		{gw, "gateway", "DEMO_SNAPSHOT", "/demo/snapshot.jsonl"},
		{wk, "worker", "PLANNER", "${PLANNER:-none}"},
	} {
		if !slices.Equal(values(c.block, c.key), []string{c.want}) {
			bad("%s block: %s %q, want %s", c.where, c.key, values(c.block, c.key), c.want)
		}
	}
	for _, c := range []struct {
		block []scanLine
		where string
		name  string
	}{{gw, "gateway", "PUBLIC_URL"}, {gw, "gateway", "TOKEN_ENC_KEY"}, {gw, "gateway", "DB_PASSWORD"}, {wk, "worker", "DB_PASSWORD"}, {db, "db", "DB_PASSWORD"}} {
		if len(mentions(c.block, "${"+c.name+":?")) == 0 {
			bad("%s block does not require %s (${%s:?...})", c.where, c.name, c.name)
		}
	}
	return p
}

// waitsForHealthyDB: depends_on:, then db:, then condition: service_healthy.
func waitsForHealthyDB(b []scanLine) bool {
	for i, l := range b {
		if l.text != "depends_on:" {
			continue
		}
		for j := i + 1; j < len(b) && b[j].indent > l.indent; j++ {
			if b[j].text == "db:" {
				return j+1 < len(b) && b[j+1].indent > b[j].indent && b[j+1].text == "condition: service_healthy"
			}
		}
	}
	return false
}

// G2

var composeVar = regexp.MustCompile(`\$\{([A-Z_]+)`)

func envExample(src string) map[string]string {
	out := map[string]string{}
	for _, l := range strings.Split(src, "\n") {
		if m := regexp.MustCompile(`^([A-Z_]+)=(.*)$`).FindStringSubmatch(l); m != nil {
			out[m[1]] = strings.TrimSpace(m[2])
		}
	}
	return out
}

func checkEnvExample(env, compose string) []string {
	var p []string
	want := map[string]bool{}
	for _, l := range contentLines(compose) {
		for _, m := range composeVar.FindAllStringSubmatch(l.text, -1) {
			want[m[1]] = true
		}
	}
	got := envExample(env)
	if len(want) != 19 {
		p = append(p, fmt.Sprintf("compose.yaml uses %d variables, want 19", len(want)))
	}
	for n := range want {
		if _, ok := got[n]; !ok {
			p = append(p, "env.example lacks "+n)
		}
	}
	for n, v := range got {
		if !want[n] {
			p = append(p, "env.example has "+n+", which compose.yaml does not use")
		}
		secret := strings.HasSuffix(n, "_SECRET") || slices.Contains([]string{"DB_PASSWORD", "TOKEN_ENC_KEY", "SMTP_PASSWORD", "ANTHROPIC_API_KEY", "PLANNER"}, n)
		if secret && v != "" {
			p = append(p, n+" is not blank")
		}
		if n == "SIGNUP" && v != "" && v != "invite" {
			p = append(p, "SIGNUP is "+v+", want blank or invite")
		}
	}
	return p
}

func TestEC2EnvExample(t *testing.T) {
	for _, p := range checkEnvExample(ec2File(t, "deploy/ec2/env.example"), ec2File(t, "deploy/ec2/compose.yaml")) {
		t.Error(p)
	}
}

var secretShapes = regexp.MustCompile(`sk-ant-|AKIA[0-9A-Z]{16}|slp_[A-Za-z0-9_-]{16}|-----BEGIN [A-Z ]*KEY|[A-Za-z0-9+/]{43}=|\b[0-9a-f]{48}\b`)

func TestEC2NoSecrets(t *testing.T) {
	n := 0
	err := filepath.WalkDir(ec2Dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		// The user's own settings files never sit here, but git ignores them if they do.
		if d.Name() == "env" || d.Name() == "backup.env" {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		n++
		if m := secretShapes.Find(b); m != nil {
			t.Errorf("%s holds something shaped like a secret (%d bytes)", d.Name(), len(m))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n < 14 {
		t.Errorf("only %d files in deploy/ec2, want the whole stack (14 or more)", n)
	}
}

// Script runs

// stubRun is one script run with stubs on PATH.
type stubRun struct {
	dir   string // a temp folder: bin/, log/
	env   []string
	stdin string
}

func newStubs(t *testing.T, stubs map[string]string) *stubRun {
	t.Helper()
	r := &stubRun{dir: t.TempDir()}
	bin := filepath.Join(r.dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range stubs {
		// Each call is one record: fields end with \037, the record with \036.
		s := "#!/bin/bash\n{ printf '" + name + "\\037'; for a in \"$@\"; do printf '%s\\037' \"$a\"; done; printf '\\036'; } >> \"$STUB_DIR/calls\"\n" + body + "\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(s), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	r.env = []string{"PATH=" + bin + ":/usr/bin:/bin:/usr/sbin:/sbin", "HOME=" + r.dir, "STUB_DIR=" + r.dir, "LC_ALL=C"}
	return r
}

func (r *stubRun) run(t *testing.T, script string, env []string, args ...string) (int, string) {
	t.Helper()
	path, err := filepath.Abs(ec2Dir + script)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/bash", append([]string{path}, args...)...)
	cmd.Env = append(slices.Clone(r.env), env...)
	cmd.Dir = r.dir
	cmd.Stdin = strings.NewReader(r.stdin)
	out, err := cmd.CombinedOutput()
	var ee *exec.ExitError
	if err != nil && !errors.As(err, &ee) {
		t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode(), string(out)
}

func (r *stubRun) calls(t *testing.T) [][]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(r.dir, "calls"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var out [][]string
	for _, rec := range strings.Split(strings.TrimSuffix(string(b), "\x1e"), "\x1e") {
		out = append(out, strings.Split(strings.TrimSuffix(rec, "\x1f"), "\x1f"))
	}
	return out
}

// optWords returns the words after name, up to the next --flag.
func optWords(call []string, name string) []string {
	i := slices.Index(call, name)
	if i < 0 {
		return nil
	}
	var out []string
	for _, a := range call[i+1:] {
		if strings.HasPrefix(a, "--") {
			break
		}
		out = append(out, a)
	}
	return out
}

func opt(call []string, name string) string {
	if v := optWords(call, name); len(v) == 1 {
		return v[0]
	}
	return ""
}

func TestEC2Sp(t *testing.T) {
	r := newStubs(t, map[string]string{"docker": `echo "limit=$COMPOSE_PARALLEL_LIMIT"`})
	code, out := r.run(t, "sp", []string{"SP_ENV=/x/env", "SP_DIR=/x/repo"}, "ps", "-a")
	want := [][]string{{"docker", "compose", "--env-file", "/x/env", "-f", "/x/repo/deploy/ec2/compose.yaml", "ps", "-a"}}
	if got := r.calls(t); code != 0 || !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("sp ps -a: exit %d, calls %q, want %q\n%s", code, got, want, out)
	}
	if strings.TrimSpace(out) != "limit=1" {
		t.Errorf("docker compose sees %q, want limit=1: one image build at a time", out)
	}
	src := ec2File(t, "deploy/ec2/sp")
	for _, d := range []string{"/etc/sleep-planner/env", "/opt/sleep-planner"} {
		if !strings.Contains(src, d) {
			t.Errorf("sp does not hold %s", d)
		}
	}
}

// G3

func TestEC2Caddyfile(t *testing.T) { reportFile(t, "deploy/ec2/Caddyfile", checkEC2Caddyfile) }

func checkEC2Caddyfile(src string) []string {
	p := checkCaddyfile(src)
	var text []string
	for _, l := range contentLines(src) {
		text = append(text, strings.Join(strings.Fields(l.text), " "))
	}
	all := strings.Join(text, "\n") + "\n"
	for _, c := range []struct {
		want string
		n    int
	}{
		{"reverse_proxy ", 1},
		{"header Strict-Transport-Security \"max-age=31536000\"\n", 1},
		{"header_down -Strict-Transport-Security\n", 1},
		{"encode /assets/* gzip\n", 1},
		{"encode ", 1},
		{"protocols h1 h2\n", 1},
		{"log default {\noutput stderr\nformat filter {\nwrap json\nfields {\nrequest delete\n}\n}\n}\n", 1},
		{"log ", 1},
		{"\nlog\n", 0},
		{"Content-Security-Policy", 0},
		{"Cache-Control", 0},
		{"PUBLIC_HOST {\n", 1},
	} {
		if n := strings.Count(all, c.want); n != c.n {
			p = append(p, fmt.Sprintf("%q found %d times, want %d", c.want, n, c.n))
		}
	}
	return p
}

// G4, G5: aws-create.sh

const (
	awsGoodKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAItestonly me@mac"
	awsRoot    = "/dev/xvdqq" // no real image uses it
	awsImage   = "ami-0testimage"
)

// awsStub answers like an account that already runs something else:
// i-other, sg-other, eipalloc-other, never tagged with our name.
// TAKEN names one read that finds our name; FAIL_N fails that writing call;
// PROFILE_ERRORS is how many run-instances calls get the "no such profile" error.
const awsStub = `
op="$1 $2"
all=" $* "
case "$2" in
describe-*|get-*|head-*|list-*|wait) ;;
*)
	n=$(($(cat "$STUB_DIR/writes" 2>/dev/null || echo 0) + 1)); echo $n > "$STUB_DIR/writes"
	if [ "$n" = "${FAIL_N:-0}" ]; then echo "An error occurred (TestFailure) when calling the operation: no" >&2; exit 254; fi ;;
esac
taken() { [ "${TAKEN:-}" = "$op" ]; }
case "$op" in
"ec2 describe-vpcs") if [ -n "${NO_VPC:-}" ]; then echo None; else echo vpc-default; fi ;;
"ec2 describe-security-groups") taken && echo sg-taken ;;
"ec2 describe-key-pairs") taken && echo key-taken ;;
"ec2 describe-instances") taken && echo i-taken ;;
"ec2 describe-addresses") if taken; then echo eipalloc-taken; elif [[ "$all" == *PublicIp* ]]; then echo 203.0.113.9; fi ;;
"iam get-role"|"iam get-instance-profile")
	if taken; then echo x; else echo "An error occurred (NoSuchEntity) when calling the operation: not found" >&2; exit 254; fi ;;
"s3api head-bucket")
	if taken; then
		if [ -n "${BUCKET_FORBIDDEN:-}" ]; then echo "An error occurred (403) when calling the HeadBucket operation: Forbidden" >&2; exit 254; fi
	else echo "An error occurred (404) when calling the HeadBucket operation: Not Found" >&2; exit 254; fi ;;
"ssm get-parameter")
	[[ "$all" == *" /aws/service/canonical/ubuntu/server/26.04/stable/current/arm64/hvm/ebs-gp3/ami-id "* ]] || exit 254
	echo ami-0testimage ;;
"ec2 describe-images") [[ "$all" == *" ami-0testimage "* ]] || exit 254; echo /dev/xvdqq ;;
"ec2 create-security-group") echo sg-new ;;
"ec2 import-key-pair") echo key-new ;;
"ec2 allocate-address") if [[ "$all" == *PublicIp* ]]; then printf 'eipalloc-new\t203.0.113.9\n'; else echo eipalloc-new; fi ;;
"ec2 associate-address") echo eipassoc-new ;;
"ec2 run-instances")
	k=$(($(cat "$STUB_DIR/tries" 2>/dev/null || echo 0) + 1)); echo $k > "$STUB_DIR/tries"
	if [ "$k" -le "${PROFILE_ERRORS:-0}" ]; then
		echo "An error occurred (InvalidParameterValue) when calling the RunInstances operation: Value (x) for parameter iamInstanceProfile.name is invalid. Invalid IAM Instance Profile name" >&2; exit 254
	fi
	if [ -n "${RUN_ERROR:-}" ]; then echo "An error occurred (InsufficientInstanceCapacity) when calling the RunInstances operation: none left" >&2; exit 254; fi
	echo i-new ;;
esac
exit 0`

type awsRun struct {
	code   int
	out    string
	calls  [][]string
	writes [][]string
}

// awsCreate runs the script with good inputs, changed by env, and answers answer.
func awsCreate(t *testing.T, answer string, env ...string) awsRun {
	t.Helper()
	r := newStubs(t, map[string]string{"aws": awsStub, "sleep": "exit 0"})
	r.stdin = answer + "\n"
	key := filepath.Join(r.dir, "key.pub")
	if err := os.WriteFile(key, []byte(awsGoodKey+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	priv := filepath.Join(r.dir, "key")
	if err := os.WriteFile(priv, []byte("-----BEGIN OPENSSH "+"PRIVATE KEY-----\nnot a real one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	all := []string{"SSH_FROM=198.51.100.7", "SSH_PUBLIC_KEY=" + key, "BUCKET=sleep-planner-test-1"}
	for _, e := range env {
		all = append(all, strings.Replace(e, "PRIVATE_KEY_FILE", priv, 1)) // the last one wins
	}
	code, out := r.run(t, "aws-create.sh", all)
	res := awsRun{code: code, out: out, calls: r.calls(t)}
	for _, c := range res.calls {
		if isAWSWrite(c) {
			res.writes = append(res.writes, c)
		}
	}
	return res
}

func isAWSWrite(c []string) bool {
	return len(c) > 2 && c[0] == "aws" && !regexp.MustCompile(`^(describe-|get-|head-|list-|wait$)`).MatchString(c[2])
}

func ops(calls [][]string, op string) [][]string {
	var out [][]string
	for _, c := range calls {
		if len(c) > 2 && c[1]+" "+c[2] == op {
			out = append(out, c)
		}
	}
	return out
}

func TestEC2CreateRefuses(t *testing.T) {
	var bad [][]string
	for _, a := range []string{"0.0.0.0", "0.0.0.0/0", "1.2.3.4/0", "1.2.3", "256.1.1.1", "10.0.0.5", "192.168.1.4", "172.20.0.1", "127.0.0.1", "100.64.0.1", "1.2.3.4;x"} {
		bad = append(bad, []string{"SSH_FROM=" + a}, []string{"SSH_FROM=198.51.100.7," + a})
	}
	bad = append(bad,
		[]string{"SSH_FROM="},
		[]string{"SSH_FROM=198.51.100.1,198.51.100.2,198.51.100.3,198.51.100.4,198.51.100.5,198.51.100.6"},
		[]string{"SSH_FROM=198.51.100.7,198.51.100.7"},
		[]string{"SIZE=t4g.large"}, []string{"SIZE=t3.small"},
		[]string{"REGION=eu-west-1"},
		[]string{"SSH_PUBLIC_KEY=PRIVATE_KEY_FILE"}, []string{"SSH_PUBLIC_KEY=/nonexistent"},
		[]string{"BUCKET=Bad_Name"}, []string{"BUCKET="},
		[]string{"NAME=bad name"},
	)
	for _, env := range bad {
		r := awsCreate(t, "yes", env...)
		if r.code != 2 || len(r.calls) != 0 {
			t.Errorf("%q: exit %d with %d aws calls, want exit 2 with 0\n%s", env, r.code, len(r.calls), r.out)
		}
	}

	for _, env := range [][]string{
		{"TAKEN=ec2 describe-security-groups"}, {"TAKEN=ec2 describe-key-pairs"}, {"TAKEN=ec2 describe-instances"},
		{"TAKEN=ec2 describe-addresses"}, {"TAKEN=iam get-role"}, {"TAKEN=iam get-instance-profile"},
		{"TAKEN=s3api head-bucket"}, {"TAKEN=s3api head-bucket", "BUCKET_FORBIDDEN=1"}, {"NO_VPC=1"},
	} {
		r := awsCreate(t, "yes", env...)
		if r.code == 0 || len(r.writes) != 0 || len(r.calls) == 0 {
			t.Errorf("%q: exit %d, %d reads and writes, %d writes, want a failure after reading and 0 writes\n%s", env, r.code, len(r.calls), len(r.writes), r.out)
		}
	}

	for _, c := range []struct {
		env    []string
		prices []string
	}{
		{nil, []string{"19.70", "6.30"}},
		{[]string{"REGION=us-east-1"}, []string{"18.30", "6.05"}},
		{[]string{"SIZE=t4g.medium"}, []string{"33.20"}},
		{[]string{"SIZE=t4g.medium", "REGION=us-east-1"}, []string{"30.60"}},
	} {
		for _, answer := range []string{"no", "", "y", "yes please"} {
			r := awsCreate(t, answer, c.env...)
			if r.code == 0 || len(r.writes) != 0 {
				t.Errorf("%q answered %q: exit %d with %d writes, want a failure with 0", c.env, answer, r.code, len(r.writes))
			}
			for _, want := range c.prices {
				if !strings.Contains(r.out, want) {
					t.Errorf("%q answered %q: the output lacks the price %s\n%s", c.env, answer, want, r.out)
				}
			}
		}
	}
}

func decode[T any](t *testing.T, what, s string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("%s is not JSON: %v\n%s", what, err, s)
	}
	return v
}

// oneOp wants exactly one such call and returns it.
func oneOp(t *testing.T, r awsRun, op string) []string {
	t.Helper()
	c := ops(r.calls, op)
	if len(c) != 1 {
		t.Fatalf("%d %s calls, want 1\n%s", len(c), op, r.out)
	}
	return c[0]
}

func canonical(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestEC2CreateMakes(t *testing.T) {
	r := awsCreate(t, "yes", "SSH_FROM=198.51.100.7,203.0.113.44")
	if r.code != 0 {
		t.Fatalf("exit %d\n%s", r.code, r.out)
	}

	// Firewall.
	type perm struct {
		IpProtocol       string
		FromPort, ToPort int
		IpRanges         []struct{ CidrIp string }
		Ipv6Ranges       []any
		UserIdGroupPairs []any
		PrefixListIds    []any
	}
	var rules []string
	for _, c := range ops(r.calls, "ec2 authorize-security-group-ingress") {
		if opt(c, "--group-id") != "sg-new" {
			t.Errorf("inbound rules go to %q, want sg-new", optWords(c, "--group-id"))
		}
		for _, p := range decode[[]perm](t, "--ip-permissions", opt(c, "--ip-permissions")) {
			if len(p.Ipv6Ranges)+len(p.UserIdGroupPairs)+len(p.PrefixListIds) > 0 {
				t.Errorf("a rule opens more than IPv4 ranges: %+v", p)
			}
			for _, ip := range p.IpRanges {
				rules = append(rules, fmt.Sprintf("%s %d-%d %s", p.IpProtocol, p.FromPort, p.ToPort, ip.CidrIp))
			}
		}
	}
	slices.Sort(rules)
	if want := []string{"tcp 22-22 198.51.100.7/32", "tcp 22-22 203.0.113.44/32", "tcp 443-443 0.0.0.0/0", "tcp 80-80 0.0.0.0/0"}; !slices.Equal(rules, want) {
		t.Errorf("inbound rules %q, want %q", rules, want)
	}

	// Role.
	if n := len(ops(r.calls, "iam attach-role-policy")); n != 0 {
		t.Errorf("%d attach-role-policy calls, want 0", n)
	}
	pol := decode[any](t, "role policy", opt(oneOp(t, r, "iam put-role-policy"), "--policy-document"))
	wantPol := decode[any](t, "want", `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":"s3:PutObject","Resource":"arn:aws:s3:::sleep-planner-test-1/db/*","Condition":{"Null":{"s3:if-none-match":"false"}}}]}`)
	if canonical(t, pol) != canonical(t, wantPol) {
		t.Errorf("role policy %s\nwant %s", canonical(t, pol), canonical(t, wantPol))
	}
	trust := decode[any](t, "trust policy", opt(oneOp(t, r, "iam create-role"), "--assume-role-policy-document"))
	wantTrust := decode[any](t, "want", `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"Service":"ec2.amazonaws.com"},"Action":"sts:AssumeRole"}]}`)
	if canonical(t, trust) != canonical(t, wantTrust) {
		t.Errorf("trust policy %s\nwant %s", canonical(t, trust), canonical(t, wantTrust))
	}

	// Bucket.
	if c := oneOp(t, r, "s3api create-bucket"); opt(c, "--create-bucket-configuration") != "LocationConstraint=ca-central-1" {
		t.Errorf("create-bucket %q, want LocationConstraint=ca-central-1", c)
	}
	block := strings.Split(opt(oneOp(t, r, "s3api put-public-access-block"), "--public-access-block-configuration"), ",")
	slices.Sort(block)
	if want := []string{"BlockPublicAcls=true", "BlockPublicPolicy=true", "IgnorePublicAcls=true", "RestrictPublicBuckets=true"}; !slices.Equal(block, want) {
		t.Errorf("public access block %q, want %q", block, want)
	}
	if enc := opt(oneOp(t, r, "s3api put-bucket-encryption"), "--server-side-encryption-configuration"); !strings.Contains(enc, `"SSEAlgorithm":"AES256"`) {
		t.Errorf("bucket encryption %s, want AES256", enc)
	}
	life := decode[any](t, "lifecycle", opt(oneOp(t, r, "s3api put-bucket-lifecycle-configuration"), "--lifecycle-configuration"))
	wantLife := decode[any](t, "want", `{"Rules":[{"ID":"expire-backups","Status":"Enabled","Filter":{"Prefix":"db/"},"Expiration":{"Days":30},"AbortIncompleteMultipartUpload":{"DaysAfterInitiation":7}}]}`)
	if canonical(t, life) != canonical(t, wantLife) {
		t.Errorf("lifecycle %s\nwant %s", canonical(t, life), canonical(t, wantLife))
	}
	bp := decode[any](t, "bucket policy", opt(oneOp(t, r, "s3api put-bucket-policy"), "--policy"))
	wantBP := decode[any](t, "want", `{"Version":"2012-10-17","Statement":[{"Sid":"TLSOnly","Effect":"Deny","Principal":"*","Action":"s3:*","Resource":["arn:aws:s3:::sleep-planner-test-1","arn:aws:s3:::sleep-planner-test-1/*"],"Condition":{"Bool":{"aws:SecureTransport":"false"}}}]}`)
	if canonical(t, bp) != canonical(t, wantBP) {
		t.Errorf("bucket policy %s\nwant %s", canonical(t, bp), canonical(t, wantBP))
	}
	if n := len(ops(r.calls, "s3api put-bucket-versioning")); n != 0 {
		t.Errorf("%d put-bucket-versioning calls, want 0", n)
	}

	// Instance.
	run := oneOp(t, r, "ec2 run-instances")
	for name, want := range map[string]string{
		"--image-id": awsImage, "--instance-type": "t4g.small", "--count": "1",
		"--security-group-ids": "sg-new", "--key-name": "sleep-planner",
		"--iam-instance-profile": "Name=sleep-planner", "--credit-specification": "CpuCredits=standard",
	} {
		if got := opt(run, name); got != want {
			t.Errorf("run-instances %s %q, want %q", name, got, want)
		}
	}
	meta := strings.Split(opt(run, "--metadata-options"), ",")
	for _, want := range []string{"HttpTokens=required", "HttpPutResponseHopLimit=1"} {
		if !slices.Contains(meta, want) {
			t.Errorf("run-instances --metadata-options %q lacks %s", meta, want)
		}
	}
	if !slices.Contains(run, "--disable-api-termination") {
		t.Error("run-instances has no --disable-api-termination")
	}
	if opt(run, "--client-token") == "" {
		t.Error("run-instances has no --client-token")
	}
	type mapping struct {
		DeviceName string
		Ebs        struct {
			Encrypted  bool
			VolumeType string
			VolumeSize int

			DeleteOnTermination bool
		}
	}
	bdm := decode[[]mapping](t, "--block-device-mappings", opt(run, "--block-device-mappings"))
	if len(bdm) != 1 || bdm[0].DeviceName != awsRoot || !bdm[0].Ebs.Encrypted || bdm[0].Ebs.VolumeType != "gp3" || bdm[0].Ebs.VolumeSize != 30 || !bdm[0].Ebs.DeleteOnTermination {
		t.Errorf("disks %+v, want one encrypted 30 GB gp3 on %s that goes with the machine", bdm, awsRoot)
	}
	if a := oneOp(t, r, "ec2 associate-address"); opt(a, "--allocation-id") != "eipalloc-new" || opt(a, "--instance-id") != "i-new" {
		t.Errorf("associate-address %q, want eipalloc-new on i-new", a)
	}
	oneOp(t, r, "ec2 allocate-address")

	// Tags. The look before a second run finds the machine and the address by this tag only.
	const tag = "Tags=[{Key=Name,Value=sleep-planner}]"
	for op, want := range map[string][]string{
		"ec2 create-security-group": {"ResourceType=security-group," + tag},
		"ec2 import-key-pair":       {"ResourceType=key-pair," + tag},
		"ec2 run-instances":         {"ResourceType=instance," + tag, "ResourceType=volume," + tag},
		"ec2 allocate-address":      {"ResourceType=elastic-ip," + tag},
	} {
		if got := optWords(oneOp(t, r, op), "--tag-specifications"); !slices.Equal(got, want) {
			t.Errorf("%s tags %q, want %q", op, got, want)
		}
	}
	for op, name := range map[string]string{"iam create-role": "--tags", "iam create-instance-profile": "--tags", "s3api put-bucket-tagging": "--tagging"} {
		want := "Key=Name,Value=sleep-planner"
		if name == "--tagging" {
			want = "TagSet=[{Key=Name,Value=sleep-planner}]"
		}
		if c := ops(r.calls, op); len(c) != 1 || opt(c[0], name) != want {
			t.Errorf("%s calls %q, want one with %s %s", op, c, name, want)
		}
	}

	// The paid pieces come last, and nothing of the other app is named.
	var order []string
	for _, c := range r.writes {
		order = append(order, c[2])
	}
	if i, j := slices.Index(order, "run-instances"), slices.Index(order, "allocate-address"); i < 0 || j < i || j != len(order)-2 || i != j-1 {
		t.Errorf("writing calls %q, want run-instances, allocate-address, associate-address last", order)
	}
	for _, c := range r.writes {
		if strings.Contains(strings.Join(c, " "), "-other") {
			t.Errorf("a writing call names another app's piece: %q", c)
		}
	}
	if !strings.Contains(r.out, "203.0.113.9") {
		t.Errorf("the output lacks the new address\n%s", r.out)
	}

	us := awsCreate(t, "yes", "REGION=us-east-1", "SIZE=t4g.medium")
	if us.code != 0 {
		t.Fatalf("us-east-1: exit %d\n%s", us.code, us.out)
	}
	if c := oneOp(t, us, "s3api create-bucket"); slices.Contains(c, "--create-bucket-configuration") {
		t.Errorf("us-east-1: %q, want no --create-bucket-configuration", c)
	}
	if got := opt(oneOp(t, us, "ec2 run-instances"), "--instance-type"); got != "t4g.medium" {
		t.Errorf("instance type %q, want t4g.medium", got)
	}
	for _, c := range us.calls {
		if opt(c, "--region") != "us-east-1" && c[1] != "iam" {
			t.Errorf("%q has no --region us-east-1", c)
		}
	}
}

func TestEC2CreateRetry(t *testing.T) {
	for _, c := range []struct {
		env   string
		tries int
		ok    bool
	}{{"PROFILE_ERRORS=2", 3, true}, {"PROFILE_ERRORS=99", 6, false}, {"RUN_ERROR=1", 1, false}} {
		r := awsCreate(t, "yes", c.env)
		runs := ops(r.calls, "ec2 run-instances")
		if len(runs) != c.tries || (r.code == 0) != c.ok {
			t.Errorf("%s: %d tries, exit %d, want %d tries, ok %v\n%s", c.env, len(runs), r.code, c.tries, c.ok, r.out)
		}
		for _, run := range runs {
			if tok := opt(run, "--client-token"); tok == "" || tok != opt(runs[0], "--client-token") {
				t.Errorf("%s: client tokens differ or are missing", c.env)
			}
		}
	}
}

func TestEC2CreateUndo(t *testing.T) {
	undo := map[string]string{
		"create-security-group": "delete-security-group", "import-key-pair": "delete-key-pair",
		"create-bucket": "delete-bucket", "create-role": "delete-role", "put-role-policy": "delete-role-policy",
		"create-instance-profile": "delete-instance-profile", "add-role-to-instance-profile": "remove-role-from-instance-profile",
		"run-instances": "terminate-instances", "allocate-address": "release-address",
	}
	// Whole lines: one with a wrong id or region fails when pasted, and the piece keeps billing.
	const region = " --region ca-central-1"
	undoLines := map[string][]string{
		"delete-security-group":             {"aws ec2 delete-security-group --group-id sg-new" + region},
		"delete-key-pair":                   {"aws ec2 delete-key-pair --key-name sleep-planner" + region},
		"delete-bucket":                     {"aws s3api delete-bucket --bucket sleep-planner-test-1" + region},
		"delete-role":                       {"aws iam delete-role --role-name sleep-planner"},
		"delete-role-policy":                {"aws iam delete-role-policy --role-name sleep-planner --policy-name add-backups"},
		"delete-instance-profile":           {"aws iam delete-instance-profile --instance-profile-name sleep-planner"},
		"remove-role-from-instance-profile": {"aws iam remove-role-from-instance-profile --instance-profile-name sleep-planner --role-name sleep-planner"},
		"terminate-instances": {
			"aws ec2 modify-instance-attribute --instance-id i-new --no-disable-api-termination" + region,
			"aws ec2 terminate-instances --instance-ids i-new" + region,
			"aws ec2 wait instance-terminated --instance-ids i-new" + region,
		},
		"release-address": {"aws ec2 release-address --allocation-id eipalloc-new" + region},
	}
	for made, u := range undo {
		if len(undoLines[u]) == 0 {
			t.Fatalf("no whole undo line known for %s (%s)", made, u)
		}
	}
	good := awsCreate(t, "yes")
	if good.code != 0 || len(good.writes) < 14 {
		t.Fatalf("the good run: exit %d, %d writing calls, want 0 and 14 or more\n%s", good.code, len(good.writes), good.out)
	}
	for n := 1; n <= len(good.writes); n++ {
		r := awsCreate(t, "yes", fmt.Sprintf("FAIL_N=%d", n))
		failed := good.writes[n-1][2]
		if r.code == 0 || len(r.writes) != n {
			t.Errorf("call %d (%s) fails: exit %d after %d writing calls, want a failure and no later one\n%s", n, failed, r.code, len(r.writes), r.out)
			continue
		}
		var want, got []string
		for _, c := range r.writes[:n-1] {
			if u, ok := undo[c[2]]; ok {
				want = append([]string{u}, want...)
			}
		}
		for _, op := range want {
			for _, l := range undoLines[op] {
				if !slices.Contains(strings.Split(r.out, "\n"), "  "+l) {
					t.Errorf("call %d (%s) fails: no undo line %q\n%s", n, failed, l, r.out)
				}
			}
		}
		all := regexp.MustCompile(`(?m)^\s*aws \S+ (\S+)( \S+)?`)
		lines := map[string]int{}
		for i, m := range all.FindAllStringSubmatch(r.out, -1) {
			op := m[1]
			if op == "wait" {
				op += m[2]
			}
			lines[op] = i
			if slices.Contains(want, op) {
				got = append(got, op)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("call %d (%s) fails: undo lines %q, want %q\n%s", n, failed, got, want, r.out)
		}
		if strings.Contains(r.out, "-other") {
			t.Errorf("call %d (%s) fails: the output names another app's piece", n, failed)
		}
		if failed == "allocate-address" || failed == "associate-address" {
			seq := []int{}
			for _, op := range []string{"modify-instance-attribute", "terminate-instances", "wait instance-terminated", "delete-security-group"} {
				i, ok := lines[op]
				if !ok {
					t.Errorf("%s fails: no undo line for %s\n%s", failed, op, r.out)
				}
				seq = append(seq, i)
			}
			if !sort.IntsAreSorted(seq) {
				t.Errorf("%s fails: undo order %v, want protection off, terminate, wait, delete the group\n%s", failed, seq, r.out)
			}
			if !strings.Contains(r.out, "--no-disable-api-termination") {
				t.Errorf("%s fails: no line turns termination protection off", failed)
			}
		}
	}
}

// G6: backup.sh

// dockerStub plays the db container. FAIL is psql, copy, list or rm.
const dockerStub = `
all=" $* "
case "$all" in
*" psql "*) cat > "$STUB_DIR/sql"; echo "users 4242"; [ "${FAIL:-}" = psql ] && exit 3 ;;
*" pg_restore "*) cat > /dev/null; [ "${FAIL:-}" = list ] && exit 1 ;;
*" cat "*) echo "dump bytes"; [ "${FAIL:-}" = copy ] && exit 1 ;;
*" rm "*) : ;;
*) echo "unexpected docker call: $*" >&2; exit 9 ;;
esac
exit 0`

const awsUploadStub = `
n=$(($(cat "$STUB_DIR/ups" 2>/dev/null || echo 0) + 1)); echo $n > "$STUB_DIR/ups"
[ "$n" = "${FAIL_UP:-0}" ] && exit 254
exit 0`

func oldPairs(t *testing.T, dir string, n int) []string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var names []string
	for i := 1; i <= n; i++ {
		s := fmt.Sprintf("202001%02dT083000Z", i)
		names = append(names, s)
		for _, ext := range []string{".dump", ".counts"} {
			if err := os.WriteFile(filepath.Join(dir, s+ext), []byte("old"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	return names
}

// pairsIn returns the stamps with both files, and every other file name.
func pairsIn(t *testing.T, dir string) (pairs, extra []string) {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	has := map[string]int{}
	for _, e := range es {
		s, ext, _ := strings.Cut(e.Name(), ".")
		if ext == "dump" || ext == "counts" {
			has[s]++
		} else {
			extra = append(extra, e.Name())
		}
	}
	for s, n := range has {
		if n == 2 {
			pairs = append(pairs, s)
		} else {
			extra = append(extra, s)
		}
	}
	slices.Sort(pairs)
	return pairs, extra
}

func TestEC2Backup(t *testing.T) {
	for _, c := range []struct {
		name    string
		env     []string
		code0   bool
		pairs   int
		uploads int
	}{
		{"good", nil, true, 7, 2},
		{"psql fails", []string{"FAIL=psql"}, false, 9, 0},
		{"copy-out fails", []string{"FAIL=copy"}, false, 9, 0},
		{"pg_restore --list fails", []string{"FAIL=list"}, false, 9, 0},
		{"first upload fails", []string{"FAIL_UP=1"}, false, 7, -1},
		{"second upload fails", []string{"FAIL_UP=2"}, false, 7, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newStubs(t, map[string]string{"docker": dockerStub, "aws": awsUploadStub, "sleep": "exit 0"})
			dir := filepath.Join(r.dir, "backups")
			old := oldPairs(t, dir, 9)
			// What a power loss leaves: health data that no later run would count or prune.
			if err := os.WriteFile(filepath.Join(dir, ".new-20200101T083000Z-1.dump"), []byte("left"), 0o600); err != nil {
				t.Fatal(err)
			}
			code, out := r.run(t, "backup.sh", append([]string{"BACKUP_DIR=" + dir, "BACKUP_BUCKET=b1", "BACKUP_REGION=ca-central-1"}, c.env...))
			if (code == 0) != c.code0 {
				t.Errorf("exit %d, want success %v\n%s", code, c.code0, out)
			}
			pairs, extra := pairsIn(t, dir)
			if len(pairs) != c.pairs || len(extra) != 0 {
				t.Errorf("%d pairs and other files %q, want %d pairs and none", len(pairs), extra, c.pairs)
			}
			calls := r.calls(t)
			var ups [][]string
			removed := ""
			for _, call := range calls {
				if call[0] == "aws" {
					ups = append(ups, call)
				}
				if call[0] == "docker" && slices.Contains(call, "rm") {
					removed = call[len(call)-1]
				}
				if call[0] == "docker" && !slices.Contains(call, "sleep-planner-db-1") {
					t.Errorf("docker call %q does not name sleep-planner-db-1", call)
				}
			}
			if c.uploads >= 0 && len(ups) != c.uploads {
				t.Errorf("%d uploads, want %d", len(ups), c.uploads)
			}
			sql, _ := os.ReadFile(filepath.Join(r.dir, "sql"))
			if removed == "" || !strings.Contains(string(sql), removed) {
				t.Errorf("the container's temp file is not removed: last rm %q", removed)
			}
			if strings.Contains(out, "4242") {
				t.Errorf("the output holds a row count:\n%s", out)
			}
			if c.pairs == 9 {
				if !slices.Equal(pairs, old) {
					t.Errorf("pairs %q, want the old ones untouched", pairs)
				}
				return
			}
			newest := pairs[len(pairs)-1]
			if !slices.Equal(pairs[:6], old[3:]) || newest <= old[8] {
				t.Errorf("pairs %q, want the 6 newest old ones and a new one", pairs)
			}
			for _, ext := range []string{".dump", ".counts"} {
				st, err := os.Stat(filepath.Join(dir, newest+ext))
				if err != nil {
					t.Fatal(err)
				}
				if st.Mode().Perm() != 0o600 || st.Size() == 0 {
					t.Errorf("%s: mode %o, %d bytes, want 600 and not empty", st.Name(), st.Mode().Perm(), st.Size())
				}
			}
			if st, err := os.Stat(dir); err != nil || st.Mode().Perm() != 0o700 {
				t.Errorf("backup folder: %v %v, want mode 700", st.Mode(), err)
			}
			keys := map[string]bool{}
			for _, u := range ups {
				if u[1] != "s3api" || u[2] != "put-object" || opt(u, "--bucket") != "b1" || opt(u, "--if-none-match") != "*" || opt(u, "--region") != "ca-central-1" {
					t.Errorf("upload %q, want s3api put-object to b1 with --if-none-match * and the region", u)
				}
				key := opt(u, "--key")
				keys[key] = true
				if want := filepath.Join(dir, strings.TrimPrefix(key, "db/")); opt(u, "--body") != want {
					t.Errorf("%s is sent from %q, want %q", key, opt(u, "--body"), want)
				}
			}
			if c.uploads == 2 && (!keys["db/"+newest+".dump"] || !keys["db/"+newest+".counts"]) {
				t.Errorf("upload keys %v, want db/%s.dump and .counts", keys, newest)
			}
			rest := string(sql)
			for _, want := range []string{"BEGIN", "REPEATABLE READ", "pg_export_snapshot", `\gset`, `\setenv SNAP`, `\!`, "pg_dump", `--snapshot="$SNAP"`, `\if :SHELL_ERROR`, "1/0", strings.TrimSpace(ec2File(t, "deploy/ec2/rowcounts.sql")), "COMMIT"} {
				i := strings.Index(rest, want)
				if i < 0 {
					t.Fatalf("the SQL text lacks %q, or has it too early:\n%s", want, sql)
				}
				rest = rest[i+len(want):]
			}
			if strings.Contains(string(sql), `\q`) {
				t.Error(`the SQL text holds \q, which exits 0 after a failed dump`)
			}
		})
	}

	for _, env := range [][]string{{"BACKUP_BUCKET=b1"}, {"BACKUP_REGION=ca-central-1"}} {
		r := newStubs(t, map[string]string{"docker": dockerStub, "aws": awsUploadStub})
		code, out := r.run(t, "backup.sh", append([]string{"BACKUP_DIR=" + filepath.Join(r.dir, "b")}, env...))
		if code != 2 || len(r.calls(t)) != 0 {
			t.Errorf("only %q set: exit %d, %d calls, want 2 and 0\n%s", env, code, len(r.calls(t)), out)
		}
	}
}

func TestEC2BackupUnits(t *testing.T) {
	for _, f := range []string{"backup.sh", "restore-check.sh"} {
		src := ec2File(t, "deploy/ec2/"+f)
		if !strings.Contains(src, "${BACKUP_DIR:-/var/backups/sleep-planner}") {
			t.Errorf("%s: the default folder is not /var/backups/sleep-planner", f)
		}
		if strings.Contains(src, "/etc/sleep-planner/env") {
			t.Errorf("%s names the secrets file", f)
		}
	}
	svc, tim := contentLines(ec2File(t, "deploy/ec2/sleep-backup.service")), contentLines(ec2File(t, "deploy/ec2/sleep-backup.timer"))
	for _, c := range []struct {
		lines []scanLine
		want  string
	}{
		{svc, "Type=oneshot"}, {svc, "EnvironmentFile=/etc/sleep-planner/backup.env"},
		{svc, "ExecStart=/opt/sleep-planner/deploy/ec2/backup.sh"},
		{tim, "OnCalendar=*-*-* 08:30:00 UTC"}, {tim, "Persistent=true"}, {tim, "WantedBy=timers.target"},
	} {
		if !slices.ContainsFunc(c.lines, func(l scanLine) bool { return l.text == c.want }) {
			t.Errorf("no unit line %s", c.want)
		}
	}
	if m := append(mentions(svc, "BACKUP_DIR"), mentions(tim, "BACKUP_DIR")...); len(m) > 0 {
		t.Errorf("a unit names BACKUP_DIR: %q", m)
	}
}

// G7: restore-check.sh

const dockerRestoreStub = `
all=" $* "
case "$all" in
" run "*) echo c1 ;;
" rm "*) : ;;
*" pg_isready "*) : ;;
*" pg_restore "*) cat > "$STUB_DIR/restored"; [ "${FAIL:-}" = restore ] && exit 1 ;;
*" psql "*) cat > /dev/null; printf '%b' "$COUNTS" ;;
*) echo "unexpected docker call: $*" >&2; exit 9 ;;
esac
exit 0`

func TestEC2RestoreCheck(t *testing.T) {
	const saved = `newest_migration 0012\nnights 5\nusers 2\n`
	for _, c := range []struct {
		name, counts, fail string
		noCounts, empty    bool
		older              bool // the older copy, named as the argument
		ok                 bool
	}{
		{name: "same", counts: saved, ok: true},
		{name: "older copy named", counts: `users 99\n`, older: true, ok: true},
		{name: "one count off", counts: `newest_migration 0012\nnights 4\nusers 2\n`},
		{name: "one table gone", counts: `newest_migration 0012\nusers 2\n`},
		{name: "restore fails", counts: saved, fail: "restore"},
		{name: "no .counts", counts: saved, noCounts: true},
		{name: "no dump", counts: saved, empty: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newStubs(t, map[string]string{"docker": dockerRestoreStub, "sleep": "exit 0"})
			dir := filepath.Join(r.dir, "b")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			write := func(name, body string) {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if !c.empty {
				write("20200101T083000Z.dump", "old")
				write("20200101T083000Z.counts", "users 99\n")
				write("20200102T083000Z.dump", "new")
				if !c.noCounts {
					write("20200102T083000Z.counts", strings.ReplaceAll(saved, `\n`, "\n"))
				}
			}
			var args []string
			dump := "new"
			if c.older {
				args, dump = []string{filepath.Join(dir, "20200101T083000Z.dump")}, "old"
			}
			code, out := r.run(t, "restore-check.sh", []string{"BACKUP_DIR=" + dir, "COUNTS=" + c.counts, "FAIL=" + c.fail}, args...)
			if got, _ := os.ReadFile(filepath.Join(r.dir, "restored")); c.ok && string(got) != dump {
				t.Errorf("restored %q, want the bytes %q", got, dump)
			}
			same := slices.Contains(strings.Split(strings.TrimSpace(out), "\n"), "SAME")
			if (code == 0) != c.ok || same != c.ok {
				t.Errorf("exit %d, SAME %v, want ok %v\n%s", code, same, c.ok, out)
			}
			if c.name == "one count off" && !strings.Contains(out, "nights") {
				t.Errorf("the output does not name the table that differs\n%s", out)
			}
			runs, rms := 0, 0
			name := ""
			for _, call := range r.calls(t) {
				if slices.Contains(call, "sleep-planner-db-1") {
					t.Errorf("call %q touches the live database", call)
				}
				switch call[1] {
				case "run":
					runs++
					name = opt(call, "--name")
					if opt(call, "--network") != "none" {
						t.Errorf("run %q, want --network none", call)
					}
				case "rm":
					if slices.Equal(call[2:4], []string{"-f", "-v"}) && call[len(call)-1] == name {
						rms++
					}
				}
			}
			if runs != rms || (c.ok && runs != 1) {
				t.Errorf("%d containers started, %d removed with -f -v", runs, rms)
			}
		})
	}
}

// G8

func TestEC2IgnoreFiles(t *testing.T) {
	check := func(path string) (int, string) {
		cmd := exec.Command("git", "-c", "core.excludesFile=/dev/null", "check-ignore", "--no-index", "-v", path)
		cmd.Dir = "../../.."
		out, err := cmd.CombinedOutput()
		var ee *exec.ExitError
		if err != nil && !errors.As(err, &ee) {
			t.Fatal(err)
		}
		return cmd.ProcessState.ExitCode(), string(out)
	}
	for _, f := range []string{".env", ".env.swp", ".env.bak", ".env~", ".env.production", ".env copy", "web/.env.local", "gateway/.env.swp", "deploy/ec2/env", "deploy/ec2/backup.env",
		"#.env#", ".#.env", "prod.env", "prod.env.bak", "deploy/ec2/env.bak", "deploy/ec2/env.swp", "deploy/ec2/.env.swp", "deploy/ec2/backup.env.bak"} {
		// -v also prints a "!" line that un-ignores, so the pattern is read too.
		code, out := check(f)
		if code != 0 || !strings.HasPrefix(out, ".gitignore:") || strings.Contains(strings.SplitN(out, "\t", 2)[0], ":!") {
			t.Errorf("%s: git check-ignore exit %d, %q, want it ignored by .gitignore", f, code, out)
		}
	}
	for _, f := range []string{".env.example", "deploy/ec2/env.example"} {
		code, out := check(f)
		if code == 0 && !strings.Contains(strings.SplitN(out, "\t", 2)[0], ":!") {
			t.Errorf("%s is ignored: %q", f, out)
		}
	}
	var di []string
	for _, l := range contentLines(ec2File(t, ".dockerignore")) {
		di = append(di, l.text)
		if strings.HasPrefix(l.text, "!") {
			t.Errorf(".dockerignore line %q lets something back in", l.text)
		}
	}
	for _, want := range []string{"**/.env*", "**/*.env*", "deploy/ec2/env*", "demo", ".git"} {
		if !slices.Contains(di, want) {
			t.Errorf(".dockerignore %q lacks %s", di, want)
		}
	}
}

// G9

// inOrder reports the first of wants that does not come after the one before it.
func inOrder(src string, wants ...string) string {
	for _, w := range wants {
		i := strings.Index(src, w)
		if i < 0 {
			return w
		}
		src = src[i+len(w):]
	}
	return ""
}

func TestEC2Guides(t *testing.T) {
	named := regexp.MustCompile(`deploy/ec2/([A-Za-z0-9][A-Za-z0-9._-]*[A-Za-z0-9])`)
	guides := map[string]string{}
	seen := map[string]bool{}
	for _, g := range []string{"SETUP.md", "DATA-MOVE.md", "BACKUP.md"} {
		guides[g] = ec2File(t, "deploy/ec2/"+g)
		for _, m := range named.FindAllStringSubmatch(guides[g], -1) {
			seen[m[1]] = true
			if _, err := os.Stat(ec2Dir + m[1]); err != nil {
				t.Errorf("%s names deploy/ec2/%s, which does not exist", g, m[1])
			}
		}
	}
	for _, f := range []string{"Caddyfile", "env.example", "aws-create.sh", "restore-check.sh", "rowcounts.sql", "after-restore.sql", "sleep-backup.service", "sleep-backup.timer"} {
		if !seen[f] {
			t.Errorf("no guide names deploy/ec2/%s", f)
		}
	}
	for _, g := range []string{"DEPLOY.md", "EDGE.md", "DATA-MOVE.md"} {
		top := strings.Join(strings.SplitN(ec2File(t, "deploy/homeserver/"+g), "\n", 4)[:3], "\n")
		if !strings.Contains(top, "deploy/ec2/SETUP.md") {
			t.Errorf("deploy/homeserver/%s does not name deploy/ec2/SETUP.md in its first 3 lines", g)
		}
	}

	setup := guides["SETUP.md"]
	before, _, ok := strings.Cut(setup, "## 7.")
	if !ok || !strings.Contains(setup[len(before):], "DATA-MOVE.md") {
		t.Fatal("SETUP.md has no step 7 that runs DATA-MOVE.md")
	}
	if miss := inOrder(before, "enable --now sleep-backup.timer", "restore-check.sh", "put-object", "get-object", "aws s3 ls s3://$B/db/", "delete-object"); miss != "" {
		t.Errorf("SETUP.md, before step 7: %q is missing or out of order", miss)
	}
	// Ubuntu 26.04's aws (2.31.35 on Python 3.14) stops on every paged s3api command with "badly formed
	// help string", before it asks AWS, so such a check would prove nothing.
	if strings.Contains(before, "s3api list-") {
		t.Error("SETUP.md, before step 7: an s3api list command, which Ubuntu 26.04's aws cannot run; use aws s3 ls")
	}
	with, without := 0, 0
	for _, l := range strings.Split(strings.ReplaceAll(before, "\\\n", " "), "\n") {
		if !strings.Contains(l, "s3api put-object") {
			continue
		}
		if strings.Contains(l, "--if-none-match") {
			with++
		} else {
			without++
		}
	}
	if with != 2 || without != 1 || !strings.Contains(before, "AccessDenied") {
		t.Errorf("SETUP.md, before step 7: %d put-object with --if-none-match and %d without, want 2 and 1, and the word AccessDenied", with, without)
	}
	// Old tokens and open invites come over with the rows, and must be closed before the gateway is reachable.
	if miss := inOrder(guides["DATA-MOVE.md"], "sp stop gateway worker", "DROP SCHEMA", "pg_restore", "echo SAME", "gateway migrate", "ON_ERROR_STOP=1", "after-restore.sql", "sp up -d"); miss != "" {
		t.Errorf("DATA-MOVE.md: %q is missing or out of order", miss)
	}
	if miss := inOrder(guides["BACKUP.md"], "sp stop gateway worker", "pg_dump", "DROP SCHEMA", "pg_restore", "--single-transaction --exit-on-error", "ON_ERROR_STOP=1", "after-restore.sql", "PLANNER=none", "sp up -d"); miss != "" {
		t.Errorf("BACKUP.md: %q is missing or out of order", miss)
	}
}

// Guard: the file scanners pass a good copy and fail each broken one.
func TestEC2Scanners(t *testing.T) {
	env := func(src string) []string { return checkEnvExample(src, goodEC2Compose) }
	for _, c := range []struct {
		name  string
		check func(string) []string
		good  string
		bad   [][2]string
	}{
		{"compose", checkEC2Compose, goodEC2Compose, [][2]string{
			{`"127.0.0.1:18471:8080"`, `"18471:8080"`},
			{`"127.0.0.1:18471:8080"`, `"127.0.0.1:8080:8080"`},
			{"    image: postgres:16-alpine\n", "    image: postgres:16-alpine\n    ports:\n      - \"127.0.0.1:5432:5432\"\n"},
			{"target: with-web", "target: api"},
			{"mem_limit: 768m", "mem_limit: 1024m"},
			{"    mem_limit: 768m\n", ""},
			{"cpus: 1.0", "cpus: 1.5"},
			{`max-size: "10m"`, `max-size: "1g"`},
			{"    restart: unless-stopped\n", ""},
			{"/var/lib/sleep-planner/pg:", "pgdata:"},
			{"/demo:ro", "/demo"},
			{"      - /var/lib/sleep-planner/demo:/demo:ro\n", "      - /var/lib/sleep-planner/demo:/demo:ro\n      - /etc:/etc\n"},
			{"  worker:\n", "  worker:\n    env_file: .env\n"},
			{"  worker:\n", "  worker:\n    network_mode: host\n"},
			{"condition: service_healthy", "condition: service_started"},
			{"pg_isready -h 127.0.0.1", "pg_isready"},
			{"      DEMO_SNAPSHOT:", "      ANTHROPIC_API_KEY: x\n      DEMO_SNAPSHOT:"},
			{"DEMO_SNAPSHOT: /demo/snapshot.jsonl", "DEMO_SNAPSHOT: /x"},
			{"      PLANNER: ", "      SMTP_HOST: x\n      PLANNER: "},
			{"      PLANNER: ", "      TOKEN_ENC_KEY: x\n      PLANNER: "},
			{"${SIGNUP:-invite}", "${SIGNUP:-open}"},
			{"${PLANNER:-none}", "${PLANNER:-claude}"},
			{"${TOKEN_ENC_KEY:?set it}", "${TOKEN_ENC_KEY}"},
			{"${PUBLIC_URL:?set it}", "${PUBLIC_URL:-}"},
			{"  db:\n    image", "  cache:\n    image: redis\n  db:\n    image"},
		}},
		{"env.example", env, goodEC2Env, [][2]string{
			{"LOG_LEVEL=info\n", ""}, {"LOG_LEVEL=info\n", "LOG_LEVEL=info\nEXTRA=1\n"},
			{"SIGNUP=invite", "SIGNUP=open"}, {"DB_PASSWORD=", "DB_PASSWORD=x"},
			{"OURA_CLIENT_SECRET=", "OURA_CLIENT_SECRET=x"}, {"PLANNER=\n", "PLANNER=claude\n"},
		}},
		{"Caddyfile", checkEC2Caddyfile, goodEC2Caddyfile, [][2]string{
			{"reverse_proxy 127.0.0.1:18471", "reverse_proxy 127.0.0.1:8080"},
			{"max-age=31536000", "max-age=60"},
			{"\t\theader_down -Strict-Transport-Security\n", ""},
			{"encode /assets/* gzip", "encode gzip"},
			{"\t\t\t\trequest delete\n", ""},
			{"\t\t\t\trequest delete\n", "\t\t\t\trequest>uri delete\n"},
			{"PUBLIC_HOST {\n", "PUBLIC_HOST {\n\tlog {\n\t}\n"},
			{"PUBLIC_HOST {\n", "PUBLIC_HOST {\n\tlog\n"},
			{"PUBLIC_HOST {\n", "PUBLIC_HOST {\n\theader Cache-Control no-store\n"},
			{"protocols h1 h2", "protocols h1 h2 h3"},
			{"\tservers {\n", "\tservers {\n\t\ttrusted_proxies static private_ranges\n"},
		}},
	} {
		if p := c.check(c.good); len(p) > 0 {
			t.Errorf("%s: the good file gives %q, want no problem", c.name, p)
		}
		for _, b := range c.bad {
			if !strings.Contains(c.good, b[0]) {
				t.Fatalf("%s: fixture lacks %q", c.name, b[0])
			}
			if p := c.check(strings.Replace(c.good, b[0], b[1], 1)); len(p) == 0 {
				t.Errorf("%s: replacing %q with %q gives no problem", c.name, b[0], b[1])
			}
		}
	}
}

const goodEC2Compose = `name: sleep-planner
services:
  gateway:
    build:
      context: ../..
      dockerfile: gateway/Dockerfile
      target: with-web
    restart: unless-stopped
    environment:
      DATABASE_URL: postgres://sleep:${DB_PASSWORD:?set it}@db:5432/sleep_planner?sslmode=disable
      PUBLIC_URL: ${PUBLIC_URL:?set it}
      SIGNUP: ${SIGNUP:-invite}
      TOKEN_ENC_KEY: ${TOKEN_ENC_KEY:?set it}
      OURA_CLIENT_ID: ${OURA_CLIENT_ID:-}
      OURA_CLIENT_SECRET: ${OURA_CLIENT_SECRET:-}
      GCAL_CLIENT_ID: ${GCAL_CLIENT_ID:-}
      GCAL_CLIENT_SECRET: ${GCAL_CLIENT_SECRET:-}
      SMTP_HOST: ${SMTP_HOST:-}
      SMTP_PORT: ${SMTP_PORT:-587}
      SMTP_USERNAME: ${SMTP_USERNAME:-}
      SMTP_PASSWORD: ${SMTP_PASSWORD:-}
      SMTP_FROM: ${SMTP_FROM:-}
      PLAN_AT_LOCAL: ${PLAN_AT_LOCAL:-}
      LOG_LEVEL: ${LOG_LEVEL:-info}
      DEMO_SNAPSHOT: /demo/snapshot.jsonl
    ports:
      - "127.0.0.1:18471:8080" # Caddy only
    volumes:
      - /var/lib/sleep-planner/demo:/demo:ro
    depends_on:
      db:
        condition: service_healthy
    logging:
      driver: json-file
      options:
        max-size: "10m"
        max-file: "3"
    mem_limit: 256m
    cpus: 0.5
  worker:
    build:
      context: ../..
      dockerfile: worker/Dockerfile
    restart: unless-stopped
    environment:
      DATABASE_URL: postgres://sleep:${DB_PASSWORD:?set it}@db:5432/sleep_planner?sslmode=disable
      PLAN_AT_LOCAL: ${PLAN_AT_LOCAL:-}
      PLANNER: ${PLANNER:-none}
      PLANNER_MODEL: ${PLANNER_MODEL:-}
      PLANNER_BATCH: ${PLANNER_BATCH:-}
      ANTHROPIC_API_KEY: ${ANTHROPIC_API_KEY:-}
    depends_on:
      db:
        condition: service_healthy
      gateway:
        condition: service_started
    logging:
      driver: json-file
      options:
        max-size: "10m"
        max-file: "3"
    mem_limit: 768m
    cpus: 1.0
  db:
    image: postgres:16-alpine
    restart: unless-stopped
    environment:
      POSTGRES_PASSWORD: ${DB_PASSWORD:?set it}
    volumes:
      - /var/lib/sleep-planner/pg:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -h 127.0.0.1 -U sleep -d sleep_planner"]
    logging:
      driver: json-file
      options:
        max-size: "10m"
        max-file: "3"
    mem_limit: 512m
    cpus: 0.5
`

const goodEC2Env = `# A comment, NAME=ignored
PUBLIC_URL=https://name.duckdns.org
DB_PASSWORD=
TOKEN_ENC_KEY=
SIGNUP=invite
OURA_CLIENT_ID=
OURA_CLIENT_SECRET=
GCAL_CLIENT_ID=
GCAL_CLIENT_SECRET=
SMTP_HOST=
SMTP_PORT=587
SMTP_USERNAME=
SMTP_PASSWORD=
SMTP_FROM=
PLAN_AT_LOCAL=
LOG_LEVEL=info
PLANNER=
PLANNER_MODEL=
PLANNER_BATCH=
ANTHROPIC_API_KEY=
`

const goodEC2Caddyfile = `# No access log, no trusted_proxies.
{
	log default {
		output stderr
		format filter {
			wrap json
			fields {
				request delete
			}
		}
	}
	servers {
		protocols h1 h2
	}
}
PUBLIC_HOST {
	encode /assets/* gzip
	header Strict-Transport-Security "max-age=31536000"
	reverse_proxy 127.0.0.1:18471 {
		header_down -Strict-Transport-Security
	}
}
`
