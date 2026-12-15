package store

import (
	"errors"
	"testing"
)

// G7 (plans/fe-ready.md, unit): "active" is set only by connecting the
// provider, never by a generic write.
func TestConnectionStatusActiveRefused(t *testing.T) {
	for _, provider := range []string{"oura", "whoop", "gcal", "msgraph"} {
		in := ConnectionInput{Provider: provider, Status: "active"}
		err := in.Normalize()
		var ve *ValidationError
		if !errors.As(err, &ve) || ve.Field != "status" {
			t.Errorf("%s status active: Normalize() = %v, want a ValidationError on status", provider, err)
		}
	}
	for _, s := range []string{"", "pending", "error", "revoked"} {
		in := ConnectionInput{Provider: "oura", Status: s}
		if err := in.Normalize(); err != nil {
			t.Errorf("status %q: Normalize() = %v, want nil", s, err)
		}
	}
}
