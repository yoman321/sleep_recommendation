package main

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// G3 (plans/log-ids-localhost.md): compose publishes every port on 127.0.0.1 only.
// No YAML library: a line scan of each ports: list is enough for this file.

func TestComposePortsLocalOnly(t *testing.T) {
	b, err := os.ReadFile("../../../deploy/compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var ports []string
	inPorts := false
	for _, line := range strings.Split(string(b), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "ports:" {
			inPorts = true
			continue
		}
		if !inPorts {
			continue
		}
		if !strings.HasPrefix(trimmed, "- ") {
			inPorts = false
			continue
		}
		item := strings.TrimSpace(strings.TrimPrefix(trimmed, "- "))
		if i := strings.Index(item, "#"); i >= 0 {
			item = strings.TrimSpace(item[:i])
		}
		ports = append(ports, strings.Trim(item, `"'`))
	}
	if len(ports) == 0 {
		t.Fatal("no ports found in deploy/compose.yaml")
	}
	for _, p := range ports {
		if !strings.HasPrefix(p, "127.0.0.1:") {
			t.Errorf("published port %q is not bound to 127.0.0.1", p)
		}
	}
}

// G9 (plans/public-api.md, D9, D10): the homeserver stack, its Caddyfile, the
// stack root's example compose file and the worker image, by line scan. Each
// block or line a check needs is found first, so an empty or misread file
// cannot pass an absence check. Comment lines are skipped.

func TestHomeserverCompose(t *testing.T) {
	reportFile(t, "deploy/homeserver/compose.yaml", checkHomeserverCompose)
}

func TestHomeserverCaddyfile(t *testing.T) {
	reportFile(t, "deploy/homeserver/Caddyfile", checkCaddyfile)
}

func TestHomeserverRootCompose(t *testing.T) {
	reportFile(t, "deploy/homeserver/root-compose.example.yaml", checkRootCompose)
}

func TestWorkerDockerfile(t *testing.T) {
	reportFile(t, "worker/Dockerfile", checkWorkerDockerfile)
}

// reportFile runs check on a file under the repo root, one error per problem.
func reportFile(t *testing.T, rel string, check func(string) []string) {
	t.Helper()
	b, err := os.ReadFile("../../../" + rel)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range check(string(b)) {
		t.Errorf("%s: %s", rel, p)
	}
}

// scanLine is one content line: blank and comment lines dropped, a trailing
// " #" comment cut, the text trimmed.
type scanLine struct {
	indent int
	text   string
}

func contentLines(src string) []scanLine {
	var out []scanLine
	for _, raw := range strings.Split(src, "\n") {
		text := strings.TrimSpace(raw)
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		if i := strings.Index(text, " #"); i >= 0 {
			text = strings.TrimSpace(text[:i])
		}
		out = append(out, scanLine{indent: len(raw) - len(strings.TrimLeft(raw, " \t")), text: text})
	}
	return out
}

// composeServices returns the service names under the top-level services:
// key, in order, and the lines inside each one's block.
func composeServices(lines []scanLine) ([]string, map[string][]scanLine) {
	var names []string
	blocks := map[string][]scanLine{}
	in, svcIndent, cur := false, -1, ""
	for _, l := range lines {
		if !in {
			in = l.indent == 0 && l.text == "services:"
			continue
		}
		if l.indent == 0 {
			break
		}
		if svcIndent < 0 {
			svcIndent = l.indent
		}
		if l.indent <= svcIndent {
			cur, _, _ = strings.Cut(l.text, ":")
			names = append(names, cur)
			continue
		}
		blocks[cur] = append(blocks[cur], l)
	}
	return names, blocks
}

func unquote(v string) string { return strings.Trim(strings.TrimSpace(v), `"'`) }

// listItems returns the "- " items of the first "key:" list in block.
func listItems(block []scanLine, key string) []string {
	for i, l := range block {
		if l.text != key+":" {
			continue
		}
		var items []string
		for _, m := range block[i+1:] {
			item := strings.HasPrefix(m.text, "- ")
			if m.indent < l.indent || (m.indent == l.indent && !item) {
				break
			}
			if item {
				items = append(items, unquote(strings.TrimPrefix(m.text, "- ")))
			}
		}
		return items
	}
	return nil
}

func hasKey(block []scanLine, key string) bool {
	for _, l := range block {
		if l.text == key+":" || strings.HasPrefix(l.text, key+": ") {
			return true
		}
	}
	return false
}

// values returns the value of every "key: value" line in block, unquoted.
func values(block []scanLine, key string) []string {
	var out []string
	for _, l := range block {
		if v, ok := strings.CutPrefix(l.text, key+": "); ok {
			out = append(out, unquote(v))
		}
	}
	return out
}

func mentions(block []scanLine, s string) []string {
	var out []string
	for _, l := range block {
		if strings.Contains(l.text, s) {
			out = append(out, l.text)
		}
	}
	return out
}

func checkHomeserverCompose(src string) []string {
	var p []string
	bad := func(format string, a ...any) { p = append(p, fmt.Sprintf(format, a...)) }
	lines := contentLines(src)
	names, blocks := composeServices(lines)
	if got := slices.Sorted(slices.Values(names)); !slices.Equal(got, []string{"db", "gateway", "worker"}) {
		bad("services %v, want exactly gateway, worker, db", names)
	}
	for _, n := range []string{"gateway", "worker", "db"} {
		if len(blocks[n]) == 0 {
			bad("service %s: block not found or empty", n)
		}
	}
	if len(p) > 0 {
		return p
	}
	gw, wk, db := blocks["gateway"], blocks["worker"], blocks["db"]

	var ports []string
	for _, n := range names {
		for _, it := range listItems(blocks[n], "ports") {
			ports = append(ports, n+" "+it)
		}
	}
	if len(ports) != 1 || ports[0] != "gateway 127.0.0.1:${GATEWAY_PORT:-18471}:8080" {
		bad("port items %q, want exactly one: gateway 127.0.0.1:${GATEWAY_PORT:-18471}:8080", ports)
	}
	if hasKey(db, "ports") {
		bad("db has ports:, want none")
	}
	for _, n := range names {
		for _, k := range []string{"mem_limit", "cpus"} {
			if !hasKey(blocks[n], k) {
				bad("service %s has no %s:", n, k)
			}
		}
	}
	if !slices.Contains(values(db, "backup.postgres"), "true") {
		bad(`db has no backup.postgres: "true"`)
	}
	if u := values(db, "backup.postgres.user"); len(u) != 1 || u[0] == "" {
		bad("db backup.postgres.user: %q, want one non-empty value", u)
	}

	var dataPaths []string
	for _, l := range lines {
		for i := 0; ; {
			j := strings.Index(l.text[i:], "/data/")
			if j < 0 {
				break
			}
			i += j
			if i == 0 || strings.ContainsRune(" \"':=[,", rune(l.text[i-1])) {
				path, _, _ := strings.Cut(l.text[i:], " ")
				dataPaths = append(dataPaths, strings.TrimRight(path, `"',]`))
			}
			i++
		}
	}
	if len(dataPaths) == 0 {
		bad("no /data/ path found")
	}
	for _, d := range dataPaths {
		if !strings.HasPrefix(d, "/data/clients/sleep-planner/") {
			bad("path %q is not under /data/clients/sleep-planner/", d)
		}
	}
	if v := listItems(gw, "volumes"); !slices.Equal(v, []string{"/data/clients/sleep-planner/demo:/demo:ro"}) {
		bad("gateway volumes %q, want only /data/clients/sleep-planner/demo:/demo:ro", v)
	}
	if !slices.Contains(values(gw, "DEMO_SNAPSHOT"), "/demo/snapshot.jsonl") {
		bad("gateway has no DEMO_SNAPSHOT: /demo/snapshot.jsonl")
	}

	for _, s := range []string{"env_file", "network_mode"} {
		if m := mentions(lines, s); len(m) > 0 {
			bad("%s found: %q", s, m)
		}
	}
	for _, l := range lines {
		if strings.Contains(strings.ToLower(l.text), "llm") {
			bad("llm found: %q", l.text)
		}
	}
	if m := mentions(gw, "ANTHROPIC"); len(m) > 0 {
		bad("gateway block holds ANTHROPIC: %q", m)
	}
	for _, s := range []string{"SMTP_", "TOKEN_ENC_KEY", "_SECRET"} {
		if m := mentions(wk, s); len(m) > 0 {
			bad("worker block holds %s: %q", s, m)
		}
	}

	for _, c := range []struct {
		block      []scanLine
		where, key string
		want       string
	}{
		{gw, "gateway", "SIGNUP", "${SIGNUP:-invite}"},
		{gw, "gateway", "TRUSTED_PROXIES", "${TRUSTED_PROXIES:-}"},
		{wk, "worker", "PLANNER", "${PLANNER:-none}"},
	} {
		if !slices.Contains(values(c.block, c.key), c.want) {
			bad("%s block has no %s: %s", c.where, c.key, c.want)
		}
	}
	if !slices.ContainsFunc(values(gw, "TOKEN_ENC_KEY"), func(v string) bool {
		return strings.HasPrefix(v, "${TOKEN_ENC_KEY:?")
	}) {
		bad("gateway block has no line starting TOKEN_ENC_KEY: ${TOKEN_ENC_KEY:?")
	}
	return p
}

func checkCaddyfile(src string) []string {
	lines := contentLines(src)
	proxy := false
	for _, l := range lines {
		if f := strings.Fields(l.text); len(f) >= 2 && f[0] == "reverse_proxy" && f[1] == "127.0.0.1:18471" {
			proxy = true
		}
	}
	if !proxy {
		return []string{"no reverse_proxy 127.0.0.1:18471 line"}
	}
	var p []string
	if len(mentions(lines, `Strict-Transport-Security "max-age=31536000"`)) == 0 {
		p = append(p, `no Strict-Transport-Security "max-age=31536000"`)
	}
	if m := mentions(lines, "trusted_proxies"); len(m) > 0 {
		p = append(p, fmt.Sprintf("trusted_proxies found: %q", m))
	}
	return p
}

var envFileDotEnv = regexp.MustCompile(`env_file:\s*\.env([\s,}\]]|$)`)

func checkRootCompose(src string) []string {
	var p []string
	lines := contentLines(src)
	if len(mentions(lines, "deploy/homeserver/compose.yaml")) == 0 {
		p = append(p, "does not name deploy/homeserver/compose.yaml")
	}
	if !slices.ContainsFunc(lines, func(l scanLine) bool { return envFileDotEnv.MatchString(l.text) }) {
		p = append(p, "has no env_file: .env")
	}
	return p
}

func checkWorkerDockerfile(src string) []string {
	var p []string
	from, workdir, binary := false, false, false
	var copies []string
	user := ""
	for _, l := range contentLines(src) {
		f := strings.Fields(l.text)
		rest := strings.TrimSpace(strings.TrimPrefix(l.text, f[0]))
		switch strings.ToUpper(f[0]) {
		case "FROM":
			from = from || (len(f) >= 2 && f[1] == "python:3.14-slim")
		case "WORKDIR":
			workdir = workdir || rest == "/app/worker"
		case "USER":
			user = rest
		case "COPY":
			var args []string
			if strings.HasPrefix(rest, "[") {
				_ = json.Unmarshal([]byte(rest), &args)
			} else {
				args = f[1:]
			}
			if len(args) > 0 {
				copies = append(copies, strings.TrimSuffix(args[len(args)-1], "/"))
			}
		}
		binary = binary || strings.Contains(l.text, "--only-binary=:all:")
	}
	if !from {
		p = append(p, "no FROM python:3.14-slim")
	}
	if !binary {
		p = append(p, "no --only-binary=:all:")
	}
	for _, d := range []string{"/app/worker/sleepworker", "/app/worker/rules", "/app/data/research", "/app/docs/label-spec.md"} {
		if !slices.Contains(copies, d) {
			p = append(p, fmt.Sprintf("no COPY to %s (COPY destinations %q)", d, copies))
		}
	}
	if !workdir {
		p = append(p, "no WORKDIR /app/worker")
	}
	// The last USER wins. D9: a numeric user that is not root.
	name, _, _ := strings.Cut(user, ":")
	if n, err := strconv.Atoi(name); err != nil || n == 0 {
		p = append(p, fmt.Sprintf("USER %q, want a numeric user other than 0 (root)", user))
	}
	return p
}

// Guard for the G9 scanners themselves: a file shaped as D9 and D10 say
// passes, and each broken copy of it fails.
func TestHomeserverScanners(t *testing.T) {
	for _, c := range []struct {
		name  string
		check func(string) []string
		good  string
		bad   [][2]string // old, new
	}{
		{"compose", checkHomeserverCompose, goodCompose, [][2]string{
			{`"127.0.0.1:${GATEWAY_PORT:-18471}:8080"`, `"${GATEWAY_PORT:-18471}:8080"`},
			{"    labels:\n", "    ports:\n      - \"127.0.0.1:5432:5432\"\n    labels:\n"},
			{"    mem_limit: 1g\n", ""},
			{"    cpus: 0.5\n  worker:", "  worker:"},
			{`backup.postgres: "true"`, `backup.postgres: "false"`},
			{"      backup.postgres.user: sleep\n", ""},
			{"/data/clients/sleep-planner/pg", "/data/pg"},
			{"      - /data/clients/sleep-planner/demo:/demo:ro\n", "      - /data/clients/sleep-planner/demo:/demo:ro\n      - /data/clients/sleep-planner/x:/x\n"},
			{"DEMO_SNAPSHOT: /demo/snapshot.jsonl", "DEMO_SNAPSHOT: /x"},
			{"  worker:\n", "  worker:\n    env_file: .env\n"},
			{"    image: postgres:16-alpine\n", "    image: postgres:16-alpine\n    networks: [default, llm]\n"},
			{"    image: postgres:16-alpine\n", "    image: postgres:16-alpine\n    network_mode: host\n"},
			{"      DEMO_SNAPSHOT:", "      ANTHROPIC_API_KEY: x\n      DEMO_SNAPSHOT:"},
			{"      PLANNER: ${PLANNER:-none}\n", "      PLANNER: ${PLANNER:-none}\n      SMTP_HOST: x\n"},
			{"      PLANNER: ${PLANNER:-none}\n", "      PLANNER: ${PLANNER:-none}\n      OURA_CLIENT_SECRET: x\n"},
			{"SIGNUP: ${SIGNUP:-invite}", "SIGNUP: ${SIGNUP:-open}"},
			{"TRUSTED_PROXIES: ${TRUSTED_PROXIES:-}", "TRUSTED_PROXIES: ${TRUSTED_PROXIES}"},
			{"PLANNER: ${PLANNER:-none}", "PLANNER: ${PLANNER:-claude}"},
			{"TOKEN_ENC_KEY: ${TOKEN_ENC_KEY:?set TOKEN_ENC_KEY in .env}", "TOKEN_ENC_KEY: ${TOKEN_ENC_KEY}"},
			{"  db:\n", "  cache:\n    image: redis\n    mem_limit: 8m\n    cpus: 0.1\n  db:\n"},
			{"services:\n", "services: {}\nx:\n"},
		}},
		{"Caddyfile", checkCaddyfile, goodCaddyfile, [][2]string{
			{"reverse_proxy 127.0.0.1:18471", "reverse_proxy 127.0.0.1:8080"},
			{"max-age=31536000", "max-age=60"},
			{"reverse_proxy 127.0.0.1:18471", "reverse_proxy 127.0.0.1:18471 {\n\t\ttrusted_proxies private_ranges\n\t}"},
		}},
		{"root compose", checkRootCompose, goodRootCompose, [][2]string{
			{"env_file: .env", "env_file: .env.local"},
			{"path: deploy/homeserver/compose.yaml", "path: compose.yaml"},
		}},
		{"Dockerfile", checkWorkerDockerfile, goodDockerfile, [][2]string{
			{"FROM python:3.14-slim", "FROM python:3.14"},
			{"--only-binary=:all: ", ""},
			{"/app/worker/sleepworker\n", "/app/sleepworker\n"},
			{"/app/worker/rules\n", "/app/rules\n"},
			{"/app/data/research", "/app/research"},
			{"/app/docs/label-spec.md", "/app/label-spec.md"},
			{"WORKDIR /app/worker", "WORKDIR /app"},
			{"USER 10001", "USER root"},
			{"USER 10001", "USER 0:0"},
			{"USER 10001\n", ""},
			{"CMD [", "USER root\nCMD ["},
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

const goodCompose = `# Comment lines are skipped: llm, env_file, network_mode, /data/x.
name: sleep-planner

services:
  gateway:
    build:
      context: ../..
      dockerfile: gateway/Dockerfile
    restart: unless-stopped
    ports:
      - "127.0.0.1:${GATEWAY_PORT:-18471}:8080" # this machine only
    environment:
      DATABASE_URL: postgres://sleep:${DB_PASSWORD:?set DB_PASSWORD in .env}@db:5432/sleep_planner?sslmode=disable
      MIGRATE_ON_START: "true"
      PUBLIC_URL: ${PUBLIC_URL:?set PUBLIC_URL in .env}
      SIGNUP: ${SIGNUP:-invite}
      TRUSTED_PROXIES: ${TRUSTED_PROXIES:-}
      TOKEN_ENC_KEY: ${TOKEN_ENC_KEY:?set TOKEN_ENC_KEY in .env}
      OURA_CLIENT_SECRET: ${OURA_CLIENT_SECRET:-}
      SMTP_HOST: ${SMTP_HOST:-}
      DEMO_SNAPSHOT: /demo/snapshot.jsonl
    volumes:
      - /data/clients/sleep-planner/demo:/demo:ro
    mem_limit: 256m
    cpus: 0.5
  worker:
    build:
      context: ../..
      dockerfile: worker/Dockerfile
    restart: unless-stopped
    environment:
      DATABASE_URL: postgres://sleep:${DB_PASSWORD:?set DB_PASSWORD in .env}@db:5432/sleep_planner?sslmode=disable
      PLANNER: ${PLANNER:-none}
      ANTHROPIC_API_KEY: ${ANTHROPIC_API_KEY:-}
    depends_on:
      db:
        condition: service_healthy
    mem_limit: 1g
    cpus: 1.0
  db:
    image: postgres:16-alpine
    restart: unless-stopped
    environment:
      POSTGRES_USER: sleep
      POSTGRES_PASSWORD: ${DB_PASSWORD:?set DB_PASSWORD in .env}
      PGDATA: /var/lib/postgresql/data/pgdata
    volumes:
      - /data/clients/sleep-planner/pg:/var/lib/postgresql/data
    labels:
      backup.postgres: "true"
      backup.postgres.user: sleep
    mem_limit: 512m
    cpus: 0.5
`

const goodCaddyfile = `# No trusted_proxies, on purpose. PUBLIC_HOST is replaced at install.
PUBLIC_HOST {
	header Strict-Transport-Security "max-age=31536000"
	reverse_proxy 127.0.0.1:18471
}
`

const goodRootCompose = `name: sleep-planner
include:
  - path: deploy/homeserver/compose.yaml
    env_file: .env
`

const goodDockerfile = `# Build context is the repo root.
FROM python:3.14-slim
COPY worker/requirements.txt /tmp/requirements.txt
RUN pip install --no-cache-dir --only-binary=:all: -r /tmp/requirements.txt
COPY worker/sleepworker /app/worker/sleepworker
COPY worker/rules /app/worker/rules
COPY data/research /app/data/research
COPY ["docs/label-spec.md", "/app/docs/label-spec.md"]
WORKDIR /app/worker
USER 10001
CMD ["python", "-m", "sleepworker", "run"]
`
