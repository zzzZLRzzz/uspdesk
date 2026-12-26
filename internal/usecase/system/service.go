package system

import "uspdesk/internal/entity"

// LogReader returns the newest lines of the application log.
type LogReader interface {
	Tail(limit int) (path string, lines []string, err error)
}

// Options carries process-level metadata for status reporting.
type Options struct {
	Version          string
	EndpointID       string
	UIAddr           string
	MockAgentEnabled bool
	DataDir          string
	ConfigPath       string
	Transports       []entity.TransportStatus
}

// Service exposes runtime status and log tailing to the delivery layer.
type Service struct {
	opts Options
	logs LogReader
}

// New returns a system service.
func New(opts Options, logs LogReader) *Service {
	return &Service{opts: opts, logs: logs}
}

// Status returns the payload for /api/status.
func (s *Service) Status() entity.SystemStatus {
	transports := s.opts.Transports
	if transports == nil {
		transports = []entity.TransportStatus{}
	}
	return entity.SystemStatus{
		Version:          s.opts.Version,
		ControllerID:     s.opts.EndpointID,
		UIAddr:           s.opts.UIAddr,
		MockAgentEnabled: s.opts.MockAgentEnabled,
		Plaintext:        true,
		DataDir:          s.opts.DataDir,
		ConfigPath:       s.opts.ConfigPath,
		Transports:       transports,
	}
}

// Logs returns the log file path and newest lines.
func (s *Service) Logs(limit int) (string, []string, error) {
	return s.logs.Tail(limit)
}
