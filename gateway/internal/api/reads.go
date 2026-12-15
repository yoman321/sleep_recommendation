package api

import (
	"net/http"
	"time"

	"sleepplanner/gateway/internal/providers/oura"
	"sleepplanner/gateway/internal/store"
)

// ouraDocumentTypes is every Oura type kept as documents: all but the two
// sample series, which live in time_series.
var ouraDocumentTypes = func() []string {
	var out []string
	for _, t := range oura.DataTypes {
		if t.Shape != oura.ShapeSamples {
			out = append(out, t.Name)
		}
	}
	return out
}()

func (s *Server) mountReads() {
	s.mux.HandleFunc("GET /v1/users/{userID}/nights/{day}/detail", s.nightDetail)
	s.mux.HandleFunc("GET /v1/users/{userID}/time-series", s.timeSeries)
	s.mux.HandleFunc("GET /v1/users/{userID}/provider-documents", s.providerDocuments)
}

func (s *Server) nightDetail(w http.ResponseWriter, r *http.Request) {
	userID, ok := pathUUID(w, r, "userID")
	if !ok {
		return
	}
	out, err := s.store.Reads.NightDetail(r.Context(), userID, r.PathValue("day"))
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) timeSeries(w http.ResponseWriter, r *http.Request) {
	userID, ok := pathUUID(w, r, "userID")
	if !ok {
		return
	}
	v := r.URL.Query()
	q := store.SeriesQuery{Metric: v.Get("metric"), Source: v.Get("source"), Context: v.Get("context")}
	for _, p := range []struct {
		name string
		dst  **time.Time
	}{{"from", &q.From}, {"to", &q.To}} {
		raw := v.Get(p.name)
		if raw == "" {
			continue
		}
		t, err := parseTimeParam(raw)
		if err != nil {
			writeStoreError(w, r, &store.ValidationError{Field: p.name, Message: "must be YYYY-MM-DD or RFC 3339"})
			return
		}
		*p.dst = &t
	}
	if err := q.Normalize(); err != nil {
		writeStoreError(w, r, err)
		return
	}
	items, err := s.store.Reads.Series(r.Context(), userID, q)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, listResponse[store.SeriesPoint]{Items: items})
}

func (s *Server) providerDocuments(w http.ResponseWriter, r *http.Request) {
	userID, ok := pathUUID(w, r, "userID")
	if !ok {
		return
	}
	f, ok := parseFilter(w, r)
	if !ok {
		return
	}
	q := store.DocumentQuery{Type: r.URL.Query().Get("type"), Types: ouraDocumentTypes, Filter: f}
	if err := q.Normalize(); err != nil {
		writeStoreError(w, r, err)
		return
	}
	items, err := s.store.Reads.OuraDocuments(r.Context(), userID, q)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, listResponse[store.Document]{Items: items})
}
