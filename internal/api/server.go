package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"uspdesk/internal/config"
	"uspdesk/internal/controller"
	"uspdesk/internal/endpointid"
	"uspdesk/internal/transport"
)

// TransportEndpoint is one agent-facing URL derived from a bound transport.
// Scope is "loopback" (same host only), "lan" (wildcard bind, LAN address) or
// "address" (transport bound to one explicit non-loopback address).
type TransportEndpoint struct {
	Scope string `json:"scope"`
	URL   string `json:"url"`
}

// TransportStatus describes a configured transport for /api/status.
type TransportStatus struct {
	Type      string              `json:"type"`
	Enabled   bool                `json:"enabled"`
	Listening bool                `json:"listening"`
	Listen    string              `json:"listen,omitempty"`
	Path      string              `json:"path,omitempty"`
	Topic     string              `json:"topic,omitempty"`
	Endpoints []TransportEndpoint `json:"endpoints,omitempty"`
}

type Options struct {
	Controller       *controller.Controller
	WebFS            fs.FS
	DataDir          string
	ConfigPath       string
	IdentityPath     string
	UIAddr           string
	Version          string
	MockAgentEnabled bool
	Transports       []TransportStatus
}

type Server struct {
	opts       Options
	indexHTML  []byte
	fileServer http.Handler
	mux        *http.ServeMux
}

func New(opts Options) (*Server, error) {
	if opts.Controller == nil {
		return nil, errors.New("controller is required")
	}
	if opts.WebFS == nil {
		return nil, errors.New("web fs is required")
	}
	index, err := fs.ReadFile(opts.WebFS, "index.html")
	if err != nil {
		return nil, fmt.Errorf("read embedded index.html: %w", err)
	}
	s := &Server{
		opts:       opts,
		indexHTML:  index,
		fileServer: http.FileServer(http.FS(opts.WebFS)),
		mux:        http.NewServeMux(),
	}
	s.mux.HandleFunc("GET /api/status", s.handleStatus)
	s.mux.HandleFunc("GET /api/devices", s.handleDevices)
	s.mux.HandleFunc("POST /api/devices/{id}/requests", s.handleDeviceRequest)
	s.mux.HandleFunc("GET /api/history", s.handleHistory)
	s.mux.HandleFunc("GET /api/trace", s.handleTrace)
	s.mux.HandleFunc("GET /api/logs", s.handleLogs)
	s.mux.HandleFunc("GET /api/identity", s.handleGetIdentity)
	s.mux.HandleFunc("PUT /api/identity", s.handlePutIdentity)
	s.mux.HandleFunc("GET /api/config", s.handleGetConfig)
	s.mux.HandleFunc("PUT /api/config/transports/ws", s.handlePutWSTransport)
	s.mux.HandleFunc("PUT /api/config/transports/mqtt", s.handlePutMQTTTransport)
	return s, nil
}

// ServeHTTP serves the embedded UI and local JSON API directly. The
// listener is loopback-only by default, so page loads do not require a token.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	if p == "/" || p == "/index.html" {
		s.serveIndex(w, r)
		return
	}
	if strings.HasPrefix(p, "/assets/") || p == "/favicon.ico" || p == "/vite.svg" {
		s.fileServer.ServeHTTP(w, r)
		return
	}
	if !strings.HasPrefix(p, "/api/") {
		http.NotFound(w, r)
		return
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) serveIndex(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(s.indexHTML)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

type statusResponse struct {
	Version          string            `json:"version"`
	ControllerID     string            `json:"controller_id"`
	UIAddr           string            `json:"ui_addr"`
	MockAgentEnabled bool              `json:"mock_agent_enabled"`
	Plaintext        bool              `json:"plaintext"`
	DataDir          string            `json:"data_dir"`
	ConfigPath       string            `json:"config_path"`
	IdentityPath     string            `json:"identity_path"`
	Transports       []TransportStatus `json:"transports"`
}

func (s *Server) handleStatus(w http.ResponseWriter, _ *http.Request) {
	transports := s.opts.Transports
	if transports == nil {
		transports = []TransportStatus{}
	}
	writeJSON(w, http.StatusOK, statusResponse{
		Version:          s.opts.Version,
		ControllerID:     s.opts.Controller.EndpointID(),
		UIAddr:           s.opts.UIAddr,
		MockAgentEnabled: s.opts.MockAgentEnabled,
		Plaintext:        true,
		DataDir:          s.opts.DataDir,
		ConfigPath:       s.opts.ConfigPath,
		IdentityPath:     s.opts.IdentityPath,
		Transports:       transports,
	})
}

func (s *Server) handleDevices(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"devices": s.opts.Controller.ListDevices()})
}

func (s *Server) handleDeviceRequest(w http.ResponseWriter, r *http.Request) {
	deviceID := r.PathValue("id")
	var body struct {
		MTPType   string          `json:"mtp_type"`
		Op        string          `json:"op"`
		Args      json.RawMessage `json:"args"`
		TimeoutMS int             `json:"timeout_ms"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body: " + err.Error()})
		return
	}
	timeout := time.Duration(body.TimeoutMS) * time.Millisecond
	entry, err := s.opts.Controller.SendRequest(r.Context(), transport.ConnType(body.MTPType), deviceID, body.Op, body.Args, timeout)
	if err != nil {
		var re *controller.RequestError
		if errors.As(err, &re) {
			writeJSON(w, re.Status, map[string]string{"error": re.Message})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

func parseLimit(r *http.Request, def, max int) int {
	v := r.URL.Query().Get("limit")
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return def
	}
	if n > max {
		return max
	}
	return n
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	limit := parseLimit(r, 50, 500)
	writeJSON(w, http.StatusOK, map[string]any{"history": s.opts.Controller.History(limit)})
}

func (s *Server) handleTrace(w http.ResponseWriter, r *http.Request) {
	limit := parseLimit(r, 100, 2000)
	writeJSON(w, http.StatusOK, map[string]any{"trace": s.opts.Controller.Trace(limit)})
}

func (s *Server) logFilePath() string {
	return filepath.Join(s.opts.DataDir, "logs", "uspdesk.log")
}

// handleLogs returns the newest lines from the uspdesk.log file so the UI can
// show the same text log that is written to disk.
func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	limit := parseLimit(r, 200, 2000)
	path := s.logFilePath()
	lines, err := tailLogLines(path, limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": path, "lines": lines})
}

// tailLogLines reads the last limit lines of path. It reads backwards in
// chunks and caps the inspected tail at 1 MiB so large log files stay cheap.
func tailLogLines(path string, limit int) ([]string, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	const chunkSize = 32 * 1024
	const maxRead = 1 << 20
	var data []byte
	pos := st.Size()
	for pos > 0 && len(data) < maxRead {
		n := int64(chunkSize)
		if n > pos {
			n = pos
		}
		if int64(len(data))+n > maxRead {
			n = maxRead - int64(len(data))
		}
		start := pos - n
		buf := make([]byte, n)
		if _, err := f.ReadAt(buf, start); err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
		data = append(buf, data...)
		pos = start
		if bytes.Count(data, []byte{'\n'}) > limit {
			break
		}
	}
	lines := strings.Split(string(data), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	// When reading stopped mid-file, the first line is likely a partial line.
	if pos > 0 && len(lines) > 0 {
		lines = lines[1:]
	}
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}
	if len(lines) > limit {
		lines = lines[len(lines)-limit:]
	}
	if lines == nil {
		lines = []string{}
	}
	return lines, nil
}

func (s *Server) handleGetIdentity(w http.ResponseWriter, _ *http.Request) {
	data, err := os.ReadFile(endpointid.Path(s.opts.DataDir))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	var f endpointid.File
	if err := json.Unmarshal(data, &f); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "parse identity.json: " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"endpoint_id": f.EndpointID})
}

func (s *Server) handlePutIdentity(w http.ResponseWriter, r *http.Request) {
	var body struct {
		EndpointID string `json:"endpoint_id"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	if err := endpointid.Save(s.opts.DataDir, body.EndpointID); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"endpoint_id":      body.EndpointID,
		"restart_required": true,
	})
}

// handleGetConfig returns the config.yaml currently stored on disk (saved
// settings, including edits that still require a restart to take effect).
func (s *Server) handleGetConfig(w http.ResponseWriter, _ *http.Request) {
	cfg, err := config.LoadOrCreate(s.opts.DataDir)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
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
	cfg, err := config.LoadOrCreate(s.opts.DataDir)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	cfg.Server.Transports.WS = body
	if err := cfg.Validate(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := cfg.Save(s.opts.DataDir); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"restart_required": true,
		"ws":               cfg.Server.Transports.WS,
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
	cfg, err := config.LoadOrCreate(s.opts.DataDir)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	cfg.Server.Transports.MQTT = body
	if err := cfg.Validate(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := cfg.Save(s.opts.DataDir); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"restart_required": true,
		"mqtt":             cfg.Server.Transports.MQTT,
	})
}
