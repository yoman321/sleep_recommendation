package demo

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"time"
)

// Snapshot is a snapshot file as read by Load: the gateway's copy that every
// demo user is filled from (plans/demo-account.md, Design 4).
type Snapshot struct {
	Meta    Meta
	Profile Profile
	Docs    []OuraDoc
	Samples []Sample
	Busy    []Busy
	Nights  []Night
	Plan    *Plan // nil: no plan line, demo users get the worker's rule plan
}

// Meta is the meta line.
type Meta struct {
	Version     int    `json:"version"`
	MadeAt      string `json:"made_at"`
	Timezone    string `json:"timezone"`
	NewestNight string `json:"newest_night"`
}

// Profile is the profile line.
type Profile struct {
	DisplayName             string `json:"display_name"`
	Timezone                string `json:"timezone"`
	PrepMinutes             int32  `json:"prep_minutes"`
	DefaultSleepNeedMinutes int32  `json:"default_sleep_need_minutes"`
	AIAdvice                *bool  `json:"ai_advice"` // nil: not set
}

// OuraDoc is an oura_doc line: one Oura document, as Oura sent it.
type OuraDoc struct {
	Type string          `json:"type"`
	Doc  json.RawMessage `json:"doc"`
}

// Sample is a sample line (ring_battery only).
type Sample struct {
	Metric string          `json:"metric"`
	TS     string          `json:"ts"`
	Value  float64         `json:"value"`
	Attrs  json.RawMessage `json:"attrs"`
}

// Busy is a busy line: start and end only.
type Busy struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// Night is a night line, without labels.refs.
type Night struct {
	Day               string          `json:"day"`
	LabelVersion      string          `json:"label_version"`
	Labels            json.RawMessage `json:"labels"`
	Flags             json.RawMessage `json:"flags"`
	MainSleepSourceID *string         `json:"main_sleep_source_id"`
}

// Plan is the plan line: the plan for the night after newest_night.
type Plan struct {
	Night             string          `json:"night"`
	EngineVersion     string          `json:"engine_version"`
	Plan              json.RawMessage `json:"plan"`
	Confidence        *string         `json:"confidence"`
	Explanation       *string         `json:"explanation"`
	ExplanationSource *string         `json:"explanation_source"`
}

// lineKeys is each kind's key set, the same allowlist WriteSnapshot writes.
// optionalKeys may be left out.
var (
	lineKeys = map[string][]string{
		"meta":     {"kind", "version", "made_at", "timezone", "newest_night"},
		"profile":  {"kind", "display_name", "timezone", "prep_minutes", "default_sleep_need_minutes", "ai_advice"},
		"oura_doc": {"kind", "type", "doc"},
		"sample":   {"kind", "metric", "ts", "value", "attrs"},
		"busy":     {"kind", "start", "end"},
		"night":    {"kind", "day", "label_version", "labels", "flags", "main_sleep_source_id"},
		"plan":     {"kind", "night", "engine_version", "plan", "confidence", "explanation", "explanation_source"},
	}
	optionalKeys = map[string]bool{"ai_advice": true}
)

// Load reads the snapshot file at path (plans/demo-account.md, Design 4). A
// missing file gives nil and no error: the demo is off. A line that is not
// JSON, or holds a key or kind outside the allowlist, another version, or a
// bad zone or date, is an error that names the line number and never the
// line's text: the file is health data.
func Load(path string) (*Snapshot, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, errors.New("demo snapshot: cannot open the file")
	}
	defer f.Close()

	s := &Snapshot{}
	r := bufio.NewReader(f)
	for n := 1; ; n++ {
		raw, err := r.ReadBytes('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("demo snapshot: cannot read line %d", n)
		}
		if line := bytes.TrimSpace(raw); len(line) > 0 {
			if e := s.add(line); e != "" {
				return nil, fmt.Errorf("demo snapshot: line %d: %s", n, e)
			}
		}
		if errors.Is(err, io.EOF) {
			break
		}
	}
	// add sets these only from a good line, and refuses a second one.
	switch {
	case s.Meta.Version == 0:
		return nil, errors.New("demo snapshot: no meta line")
	case s.Profile.Timezone == "":
		return nil, errors.New("demo snapshot: no profile line")
	}
	return s, nil
}

// add reads one line into s. It returns what is wrong, with no value in it,
// or "".
func (s *Snapshot) add(line []byte) string {
	var keys map[string]json.RawMessage
	if json.Unmarshal(line, &keys) != nil {
		return "not a JSON object"
	}
	var kind string
	if json.Unmarshal(keys["kind"], &kind) != nil {
		return "no kind"
	}
	allowed, ok := lineKeys[kind]
	if !ok {
		return "unknown kind"
	}
	for k := range keys {
		if !slices.Contains(allowed, k) {
			return "a key outside the " + kind + " allowlist"
		}
	}
	for _, k := range allowed {
		if _, ok := keys[k]; !ok && !optionalKeys[k] {
			return "a " + kind + " line without " + k
		}
	}
	bad := "a " + kind + " line that does not read"
	switch kind {
	case "meta":
		if s.Meta.Version != 0 || json.Unmarshal(line, &s.Meta) != nil {
			return bad
		}
		if s.Meta.Version != Version {
			return fmt.Sprintf("version is not %d", Version)
		}
		if !validZone(s.Meta.Timezone) || !validDay(s.Meta.NewestNight) {
			return bad
		}
	case "profile":
		if s.Profile.Timezone != "" || json.Unmarshal(line, &s.Profile) != nil || !validZone(s.Profile.Timezone) {
			return bad
		}
	case "oura_doc":
		var d OuraDoc
		if json.Unmarshal(line, &d) != nil || !slices.Contains(OuraTypes, d.Type) {
			return bad
		}
		s.Docs = append(s.Docs, d)
	case "sample":
		var x Sample
		if json.Unmarshal(line, &x) != nil || !validTime(x.TS) {
			return bad
		}
		s.Samples = append(s.Samples, x)
	case "busy":
		var b Busy
		if json.Unmarshal(line, &b) != nil || !validTime(b.Start) || !validTime(b.End) {
			return bad
		}
		s.Busy = append(s.Busy, b)
	case "night":
		var x Night
		if json.Unmarshal(line, &x) != nil || !validDay(x.Day) {
			return bad
		}
		s.Nights = append(s.Nights, x)
	case "plan":
		var p Plan
		if s.Plan != nil || json.Unmarshal(line, &p) != nil || !validDay(p.Night) {
			return bad
		}
		s.Plan = &p
	}
	return ""
}

func validZone(name string) bool {
	_, err := time.LoadLocation(name)
	return name != "" && err == nil
}

func validDay(d string) bool {
	_, err := time.Parse(time.DateOnly, d)
	return err == nil
}

func validTime(v string) bool {
	_, err := time.Parse(time.RFC3339Nano, v)
	return err == nil
}
