package server

import (
	"encoding/json"
	"net/http"
	"time"
)

// healthResponse is the JSON structure returned by the /healthz endpoint.
type healthResponse struct {
	Status  string `json:"status"`
	Version string `json:"version"`
	Uptime  string `json:"uptime"`
	DB      string `json:"db"`
}

// handleHealthz returns a JSON health check response.
// It pings the database and reports overall system status.
func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	status := "ok"
	dbStatus := "ok"

	if s.store != nil {
		if err := s.store.Ping(r.Context()); err != nil {
			dbStatus = "error"
			status = "degraded"
		}
	} else {
		dbStatus = "not configured"
	}

	resp := healthResponse{
		Status:  status,
		Version: s.version,
		Uptime:  time.Since(s.startTime).Truncate(time.Second).String(),
		DB:      dbStatus,
	}

	w.Header().Set("Content-Type", "application/json")
	if status != "ok" {
		w.WriteHeader(http.StatusServiceUnavailable)
	}
	json.NewEncoder(w).Encode(resp)
}
