package demo

import (
	"encoding/json"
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

// Load reads a snapshot file. Stub for the demo-users gates.
func Load(path string) (*Snapshot, error) {
	return nil, nil
}
