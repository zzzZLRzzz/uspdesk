package restapi

import (
	"encoding/json"
	"io"
	"net/http"

	"uspdesk/internal/config"
)

func (s *Server) handleGetIdentity(w http.ResponseWriter, _ *http.Request) {
	id, err := s.opts.Settings.Identity()
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, identityResponse{EndpointID: id})
}

func (s *Server) handlePutIdentity(w http.ResponseWriter, r *http.Request) {
	var body identityRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	id, err := s.opts.Settings.UpdateIdentity(body.EndpointID)
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"endpoint_id":      id,
		"restart_required": true,
	})
}

// handleGetConfig returns the config.yaml currently stored on disk (saved
// settings, including edits that still require a restart to take effect).
func (s *Server) handleGetConfig(w http.ResponseWriter, _ *http.Request) {
	cfg, err := s.opts.Settings.Config()
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

// handlePutWSTransport validates and saves the WebSocket transport settings.
// Changes take effect after uspdesk restarts.
func (s *Server) handlePutWSTransport(w http.ResponseWriter, r *http.Request) {
	var body config.WSTransportConfig
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body: " + err.Error()})
		return
	}
	ws, err := s.opts.Settings.UpdateWSTransport(body)
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"restart_required": true,
		"ws":               ws,
	})
}

// handlePutMQTTTransport validates and saves the MQTT transport settings.
// Changes take effect after uspdesk restarts.
func (s *Server) handlePutMQTTTransport(w http.ResponseWriter, r *http.Request) {
	var body config.MQTTTransportConfig
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body: " + err.Error()})
		return
	}
	mqtt, err := s.opts.Settings.UpdateMQTTTransport(body)
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"restart_required": true,
		"mqtt":             mqtt,
	})
}

// handlePutWSSTransport validates and saves the WSS transport settings.
func (s *Server) handlePutWSSTransport(w http.ResponseWriter, r *http.Request) {
	var body config.WSSTransportConfig
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body: " + err.Error()})
		return
	}
	wss, err := s.opts.Settings.UpdateWSSTransport(body)
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"restart_required": true,
		"wss":              wss,
	})
}

// handlePutMQTTSTransport validates and saves the MQTTS transport settings.
func (s *Server) handlePutMQTTSTransport(w http.ResponseWriter, r *http.Request) {
	var body config.MQTTSTransportConfig
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body: " + err.Error()})
		return
	}
	mqtts, err := s.opts.Settings.UpdateMQTTSTransport(body)
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"restart_required": true,
		"mqtts":            mqtts,
	})
}
