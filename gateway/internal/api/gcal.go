package api

import (
	"time"

	"sleepplanner/gateway/internal/providers/gcal"
	"sleepplanner/gateway/internal/store"
)

// GCalConfigured reports whether Google Calendar can run on this server.
func (c Config) GCalConfigured() bool { return false } // stub for the day-plan gates

// NewGCalClient builds the Google Calendar sync client from cfg. now is the
// clock (nil: time.Now); the sync route and the scheduler share this.
func NewGCalClient(st *store.Store, cfg Config, now func() time.Time) *gcal.Client { // stub for the day-plan gates
	return gcal.NewClient(gcal.Config{Store: st, Sealer: cfg.Sealer, Now: now})
}
