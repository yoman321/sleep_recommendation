package demo

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"sleepplanner/gateway/internal/db"
	"sleepplanner/gateway/internal/demo/demotest"
)

// allowed is each line kind's exact key set (plans/demo-account.md, Design 1).
var allowed = map[string][]string{
	"meta":     {"kind", "version", "made_at", "timezone", "newest_night"},
	"profile":  {"kind", "display_name", "timezone", "prep_minutes", "default_sleep_need_minutes", "ai_advice"},
	"oura_doc": {"kind", "type", "doc"},
	"sample":   {"kind", "metric", "ts", "value", "attrs"},
	"busy":     {"kind", "start", "end"},
	"night":    {"kind", "day", "label_version", "labels", "flags", "main_sleep_source_id"},
	"plan":     {"kind", "night", "engine_version", "plan", "confidence", "explanation", "explanation_source"},
}

func readOnlyPool(t *testing.T, url string) *pgxpool.Pool {
	t.Helper()
	src, err := db.OpenReadOnly(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(src.Close)
	return src
}

// lines reads a snapshot file as one map per line.
func lines(t *testing.T, path string) []map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		var m map[string]any
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			t.Fatalf("line %d is not a JSON object: %v", len(out)+1, err)
		}
		out = append(out, m)
	}
	return out
}

func byKind(ls []map[string]any) map[string][]map[string]any {
	out := map[string][]map[string]any{}
	for _, l := range ls {
		k, _ := l["kind"].(string)
		out[k] = append(out[k], l)
	}
	return out
}

func keys(m map[string]any) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func idleInTx(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_stat_activity
		WHERE datname = current_database() AND state LIKE 'idle in transaction%'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// G3 (plans/demo-account.md): the snapshot of F holds the allowlisted lines
// of S only, no secret, as a 0600 file in a 0700 folder, and leaves the
// source as it was.
func TestWriteSnapshot(t *testing.T) {
	f := demotest.Seed(t, demotest.F)
	ctx := context.Background()
	src := readOnlyPool(t, f.URL)
	before := demotest.TableHashes(t, f.Pool)
	path := filepath.Join(t.TempDir(), "demo", "snapshot.jsonl")

	// Two users and no id: refused, no file.
	if _, err := WriteSnapshot(ctx, src, "", path, false); err == nil || !strings.Contains(err.Error(), "2 users") {
		t.Errorf("no user id with 2 users: err %v, want one naming 2 users", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("no user id: a file was written (%v)", err)
	}

	n, err := WriteSnapshot(ctx, src, f.S, path, false)
	if err != nil {
		t.Fatalf("WriteSnapshot(S): %v", err)
	}
	ls := lines(t, path)
	if n != 53 || len(ls) != 53 {
		t.Errorf("lines: returned %d, file %d; want 53", n, len(ls))
	}
	k := byKind(ls)
	for kind, want := range map[string]int{"meta": 1, "profile": 1, "oura_doc": 35, "sample": 4, "busy": 3, "night": 8, "plan": 1} {
		if len(k[kind]) != want {
			t.Errorf("%s lines: %d, want %d", kind, len(k[kind]), want)
		}
	}
	for i, l := range ls {
		kind, _ := l["kind"].(string)
		want, ok := allowed[kind]
		if !ok {
			t.Errorf("line %d: unknown kind %q", i+1, kind)
			continue
		}
		w := slices.Clone(want)
		slices.Sort(w)
		if got := keys(l); !slices.Equal(got, w) {
			t.Errorf("line %d (%s): keys %v, want %v", i+1, kind, got, w)
		}
	}

	if m := k["meta"]; len(m) == 1 && (m[0]["newest_night"] != "2026-12-19" || m[0]["timezone"] != "America/Toronto") {
		t.Errorf("meta = %v", m[0])
	}
	if p := k["profile"]; len(p) == 1 {
		if p[0]["ai_advice"] != true || p[0]["display_name"] != "Sam" || p[0]["prep_minutes"] != 45.0 || p[0]["default_sleep_need_minutes"] != 450.0 {
			t.Errorf("profile = %v", p[0])
		}
	}
	types := map[string]int{}
	for _, d := range k["oura_doc"] {
		typ, _ := d["type"].(string)
		types[typ]++
		doc, _ := d["doc"].(map[string]any)
		switch {
		case typ == "personal_info":
			if _, has := doc["email"]; has || doc["age"] != 41.0 {
				t.Errorf("personal_info doc = %v, want no email and age 41", doc)
			}
		case typ == "sleep" && doc["day"] == "2026-12-19":
			if doc["total_sleep_duration"] != 25420.0 {
				t.Errorf("2026-12-19 sleep: total %v, want the newer version's 25420", doc["total_sleep_duration"])
			}
		}
	}
	if want := map[string]int{"sleep": 8, "daily_sleep": 8, "daily_readiness": 8, "daily_activity": 8, "workout": 2, "personal_info": 1}; !mapsEqual(types, want) {
		t.Errorf("oura_doc types = %v, want %v", types, want)
	}
	for _, s := range k["sample"] {
		if s["metric"] != "ring_battery" {
			t.Errorf("sample metric %v, want ring_battery only", s["metric"])
		}
	}
	for _, nl := range k["night"] {
		labels, _ := nl["labels"].(map[string]any)
		if _, has := labels["refs"]; has {
			t.Errorf("night %v: labels hold refs", nl["day"])
		}
		want := any("sleep-" + nl["day"].(string))
		if nl["day"] == "2026-12-12" {
			want = nil
		}
		if nl["main_sleep_source_id"] != want {
			t.Errorf("night %v: main_sleep_source_id %v, want %v", nl["day"], nl["main_sleep_source_id"], want)
		}
	}
	if p := k["plan"]; len(p) == 1 {
		plan, _ := p[0]["plan"].(map[string]any)
		advice, _ := plan["advice"].([]any)
		if p[0]["night"] != "2026-12-20" || p[0]["explanation"] != "newer" || len(advice) != 2 {
			t.Errorf("plan = %v, want the newest for 2026-12-20 with 2 advice items", p[0])
		}
	}

	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(body, []byte(`"metric":"heart_rate"`)) {
		t.Error("the file holds a heart_rate sample")
	}
	for _, s := range f.Secrets {
		if bytes.Contains(body, []byte(s)) {
			t.Errorf("the file holds a secret (%.12s...)", s)
		}
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("file mode %v (%v), want 0600", fi.Mode().Perm(), err)
	}
	if fi, err := os.Stat(filepath.Dir(path)); err != nil || fi.Mode().Perm() != 0o700 {
		t.Errorf("folder mode %v (%v), want 0700", fi.Mode().Perm(), err)
	}
	if n := idleInTx(t, f.Pool); n != 0 {
		t.Errorf("%d source sessions idle in transaction after the snapshot, want 0", n)
	}
	if after := demotest.TableHashes(t, f.Pool); !mapsEqual(after, before) {
		t.Error("source rows changed")
	}
}

// G4 (plans/demo-account.md): no plan for newest_night + 1 means no plan
// line (F2); a kept document with no id fails, naming its type (F3).
func TestWriteSnapshotEdges(t *testing.T) {
	ctx := context.Background()
	f2 := demotest.Seed(t, demotest.F2)
	path := filepath.Join(t.TempDir(), "f2.jsonl")
	n, err := WriteSnapshot(ctx, readOnlyPool(t, f2.URL), f2.S, path, false)
	if err != nil {
		t.Fatalf("F2: %v", err)
	}
	if ls := lines(t, path); n != 52 || len(ls) != 52 || len(byKind(ls)["plan"]) != 0 {
		t.Errorf("F2: %d lines (returned %d), %d plan; want 52 and 0", len(ls), n, len(byKind(ls)["plan"]))
	}

	f3 := demotest.Seed(t, demotest.F3)
	path3 := filepath.Join(t.TempDir(), "f3.jsonl")
	if _, err := WriteSnapshot(ctx, readOnlyPool(t, f3.URL), f3.S, path3, false); err == nil || !strings.Contains(err.Error(), "personal_info") {
		t.Errorf("F3: err %v, want one naming personal_info", err)
	}
	if _, err := os.Stat(path3); !os.IsNotExist(err) {
		t.Errorf("F3: a file was written (%v)", err)
	}
}

// G5 (plans/demo-account.md): a snapshot is fixed: a second write is refused
// unless forced, and a forced write is whole and 0600.
func TestWriteSnapshotForce(t *testing.T) {
	f := demotest.Seed(t, demotest.F)
	ctx := context.Background()
	src := readOnlyPool(t, f.URL)
	path := filepath.Join(t.TempDir(), "snapshot.jsonl")
	if _, err := WriteSnapshot(ctx, src, f.S, path, false); err != nil {
		t.Fatalf("first write: %v", err)
	}
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := WriteSnapshot(ctx, src, f.S, path, false); err == nil {
		t.Error("second write without force: no error")
	}
	if again, _ := os.ReadFile(path); !bytes.Equal(again, first) {
		t.Error("second write without force changed the file")
	}
	n, err := WriteSnapshot(ctx, src, f.S, path, true)
	if err != nil || n != 53 || len(lines(t, path)) != 53 {
		t.Errorf("forced write: %d lines, %v; want 53", n, err)
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("forced file mode %v (%v), want 0600", fi.Mode().Perm(), err)
	}
}

func mapsEqual[V comparable](a, b map[string]V) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}
