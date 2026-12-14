package api_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"
)

// Gate for the scope prefix (user's decision, 2026-12-13, after the phase 6
// sandbox run): Oura's token response names granted scopes as "extapi:personal",
// not "personal". A leading "extapi:" is ignored when reading granted scopes.
// Plain names keep working (G3 TestOuraCallback). The stored scopes column is
// not checked either way.

// extapi puts Oura's real prefix on each scope name.
func extapi(scopes []string) []string {
	out := make([]string, len(scopes))
	for i, s := range scopes {
		out[i] = "extapi:" + s
	}
	return out
}

func TestOuraCallbackPrefixedScopes(t *testing.T) {
	env := newSyncEnv(t)
	env.fake.setDocs("sleep") // an empty page

	// syncNoticeScopes syncs sleep, wants 200 with sleep ok, and returns the
	// notice's missing_scopes, or nil when the response has no notice.
	syncNoticeScopes := func(t *testing.T, uid string, wantNotice bool) []string {
		t.Helper()
		status, body := env.sync(t, uid, syncQuery("sleep"))
		if status != http.StatusOK {
			t.Fatalf("sync: status %d, want 200; body %s", status, body)
		}
		rep := parseSync(t, body, wantNotice)
		if got := rep.types["sleep"].Status; got != "ok" {
			t.Errorf("types.sleep.status = %q, want ok", got)
		}
		if rep.notice == nil {
			return nil
		}
		var got []string
		if err := json.Unmarshal(rep.notice["missing_scopes"], &got); err != nil {
			t.Errorf("notice.missing_scopes %s does not decode: %v", rep.notice["missing_scopes"], err)
		}
		return got
	}

	t.Run("all 10 granted with extapi prefix", func(t *testing.T) {
		uid := env.newUser(t)
		env.reconnect(t, ouraAuthorizePath(uid), extapi(ouraScopes))

		status, missing, _ := env.connection(t, uid)
		if status != "active" {
			t.Errorf("connection status %q, want active", status)
		}
		if len(missing) != 0 {
			t.Errorf("missing_scopes = %v (%d) after all 10 were granted as extapi:<name>, want empty", missing, len(missing))
		}
		if got := syncNoticeScopes(t, uid, false); got != nil {
			t.Errorf("sync notice missing_scopes = %v, want no notice", got)
		}
	})

	t.Run("9 of 10 granted with extapi prefix, spo2 refused", func(t *testing.T) {
		uid := env.newUser(t)
		nine := slices.DeleteFunc(slices.Clone(ouraScopes), func(s string) bool { return s == "spo2" })
		env.reconnect(t, ouraAuthorizePath(uid), extapi(nine))

		_, missing, _ := env.connection(t, uid)
		if !slices.Equal(missing, []string{"spo2"}) {
			t.Errorf("missing_scopes = %v (%d), want exactly [spo2]", missing, len(missing))
		}
		if got := syncNoticeScopes(t, uid, true); !slices.Equal(got, []string{"spo2"}) {
			t.Errorf("sync notice missing_scopes = %v, want exactly [spo2]", got)
		}
	})

	t.Run("prefixed name not asked for changes nothing", func(t *testing.T) {
		uid := env.newUser(t)
		nine := slices.DeleteFunc(slices.Clone(ouraScopes), func(s string) bool { return s == "spo2" })
		env.reconnect(t, ouraAuthorizePath(uid), append(extapi(nine), "extapi:email"))

		_, missing, _ := env.connection(t, uid)
		if !slices.Equal(missing, []string{"spo2"}) {
			t.Errorf("missing_scopes = %v (%d) with extapi:email granted too, want exactly [spo2]", missing, len(missing))
		}
	})
}
