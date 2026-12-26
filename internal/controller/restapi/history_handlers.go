package restapi

import (
	"net/http"

	"uspdesk/internal/entity"
)

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	limit := parseLimit(r, 50, 500)
	history := s.opts.Devices.History(limit)
	if history == nil {
		history = []entity.HistoryEntry{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"history": history})
}

func (s *Server) handleTrace(w http.ResponseWriter, r *http.Request) {
	limit := parseLimit(r, 100, 2000)
	trace := s.opts.Devices.Trace(limit)
	if trace == nil {
		trace = []entity.TraceEntry{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"trace": trace})
}
