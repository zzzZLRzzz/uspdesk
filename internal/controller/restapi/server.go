// Package restapi is the HTTP delivery layer for the embedded web UI and
// local JSON API.
package restapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"uspdesk/internal/config"
	"uspdesk/internal/entity"
)

// DeviceUsecase is the subset of the USP service used by HTTP handlers.
type DeviceUsecase interface {
	ListDevices() []entity.Device
	SendRequest(ctx context.Context, connType entity.ConnType, deviceID, opStr string, args json.RawMessage, timeout time.Duration) (*entity.HistoryEntry, error)
	History(limit int) []entity.HistoryEntry
	Trace(limit int) []entity.TraceEntry
}

// SettingsUsecase manages persisted settings and controller identity.
type SettingsUsecase interface {
	Config() (config.Config, error)
	ConfigPath() string
	Identity() (string, error)
	UpdateIdentity(endpointID string) (string, error)
	UpdateWSTransport(next config.WSTransportConfig) (config.WSTransportConfig, error)
	UpdateWSSTransport(next config.WSSTransportConfig) (config.WSSTransportConfig, error)
	UpdateMQTTTransport(next config.MQTTTransportConfig) (config.MQTTTransportConfig, error)
	UpdateMQTTSTransport(next config.MQTTSTransportConfig) (config.MQTTSTransportConfig, error)
}

// SystemUsecase exposes runtime status and logs.
type SystemUsecase interface {
	Status() entity.SystemStatus
	Logs(limit int) (string, []string, error)
}

// TemplateUsecase manages saved request templates.
type TemplateUsecase interface {
	List() ([]entity.RequestTemplate, error)
	Create(name, op, args string) (entity.RequestTemplate, error)
	Update(id, name, op, args string) (entity.RequestTemplate, error)
	Delete(id string) error
}

type Options struct {
	Devices   DeviceUsecase
	Settings  SettingsUsecase
	System    SystemUsecase
	Templates TemplateUsecase
	WebFS     fs.FS
}

type Server struct {
	opts       Options
	indexHTML  []byte
	fileServer http.Handler
	mux        *http.ServeMux
}

func New(opts Options) (*Server, error) {
	if opts.Devices == nil {
		return nil, errors.New("device usecase is required")
	}
	if opts.Settings == nil {
		return nil, errors.New("settings usecase is required")
	}
	if opts.System == nil {
		return nil, errors.New("system usecase is required")
	}
	if opts.Templates == nil {
		return nil, errors.New("template usecase is required")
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
	s.registerRoutes()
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

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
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
