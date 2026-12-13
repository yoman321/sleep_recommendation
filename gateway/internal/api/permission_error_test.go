package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/google/uuid"
)

// G14b (plans/oura-ingest.md, "Permission errors"; paired with G14 by the
// user, 2026-12-12): an Oura permission error carries action_url, and a plain
// error still has no action_url key. No phase 2 route returns a permission
// error, so this tests the writer directly.
func TestOuraPermissionError(t *testing.T) {
	userID := uuid.NewString()
	wantURL := "/v1/users/" + userID + "/connections/oura/authorize"

	// decode returns the error object's keys and values. Values that are not
	// strings fail the test: the plan's shape has only strings.
	decode := func(t *testing.T, rec *httptest.ResponseRecorder) map[string]string {
		t.Helper()
		var body struct {
			Error map[string]json.RawMessage `json:"error"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("body is not JSON: %v; body %q", err, rec.Body.Bytes())
		}
		out := make(map[string]string, len(body.Error))
		for k, raw := range body.Error {
			var s string
			if err := json.Unmarshal(raw, &s); err != nil {
				t.Fatalf("error.%s is not a string: %s", k, raw)
			}
			out[k] = s
		}
		return out
	}
	keys := func(m map[string]string) []string {
		var ks []string
		for k := range m {
			ks = append(ks, k)
		}
		slices.Sort(ks)
		return ks
	}
	wantKeys := []string{"action_url", "code", "message"}

	t.Run("oura_not_connected", func(t *testing.T) {
		rec := httptest.NewRecorder()
		writeOuraPermissionError(rec, userID, ouraNotConnected)

		if rec.Code != http.StatusConflict {
			t.Errorf("status %d, want 409; body %s", rec.Code, rec.Body.Bytes())
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
			t.Errorf("Content-Type %q, want application/json", ct)
		}
		got := decode(t, rec)
		if _, ok := got["action_url"]; !ok {
			t.Errorf("error has no action_url key; body %s", rec.Body.Bytes())
		}
		if !slices.Equal(keys(got), wantKeys) {
			t.Errorf("error keys %v, want %v", keys(got), wantKeys)
		}
		if got["code"] != "oura_not_connected" {
			t.Errorf("code %q, want oura_not_connected", got["code"])
		}
		if want := "Connect your Oura ring so we can read your sleep data."; got["message"] != want {
			t.Errorf("message %q, want %q", got["message"], want)
		}
		if got["action_url"] != wantURL {
			t.Errorf("action_url %q, want %q", got["action_url"], wantURL)
		}
	})

	// The message text is phase 3's (the user changed it), so only its
	// presence is checked here.
	t.Run("oura_reconnect_needed", func(t *testing.T) {
		rec := httptest.NewRecorder()
		writeOuraPermissionError(rec, userID, ouraReconnectNeeded)

		if rec.Code != http.StatusConflict {
			t.Errorf("status %d, want 409; body %s", rec.Code, rec.Body.Bytes())
		}
		got := decode(t, rec)
		if !slices.Equal(keys(got), wantKeys) {
			t.Errorf("error keys %v, want %v", keys(got), wantKeys)
		}
		if got["code"] != "oura_reconnect_needed" {
			t.Errorf("code %q, want oura_reconnect_needed", got["code"])
		}
		if got["message"] == "" {
			t.Errorf("message is empty")
		}
		if got["action_url"] != wantURL {
			t.Errorf("action_url %q, want %q", got["action_url"], wantURL)
		}
	})

	// Guard: the new field stays off every other error.
	t.Run("plain error has no action_url", func(t *testing.T) {
		rec := httptest.NewRecorder()
		writeError(rec, http.StatusNotFound, "not_found", "no such record")

		if rec.Code != http.StatusNotFound {
			t.Errorf("status %d, want 404", rec.Code)
		}
		got := decode(t, rec)
		if _, ok := got["action_url"]; ok {
			t.Errorf("plain error has an action_url key; body %s", rec.Body.Bytes())
		}
		if want := `{"error":{"code":"not_found","message":"no such record"}}` + "\n"; rec.Body.String() != want {
			t.Errorf("body %q, want %q", rec.Body.String(), want)
		}
	})
}
