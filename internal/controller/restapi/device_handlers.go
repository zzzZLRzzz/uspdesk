package restapi

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"uspdesk/internal/entity"
)

func (s *Server) handleDevices(w http.ResponseWriter, _ *http.Request) {
	devices := s.opts.Devices.ListDevices()
	if devices == nil {
		devices = []entity.Device{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": devices})
}

func (s *Server) handleDeviceRequest(w http.ResponseWriter, r *http.Request) {
	deviceID := r.PathValue("id")
	var body deviceRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body: " + err.Error()})
		return
	}
	timeout := time.Duration(body.TimeoutMS) * time.Millisecond
	entry, err := s.opts.Devices.SendRequest(r.Context(), entity.ConnType(body.MTPType), deviceID, body.Op, body.Args, timeout)
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, entry)
}
