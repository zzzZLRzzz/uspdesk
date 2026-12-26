package file

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"uspdesk/internal/entity"
)

// RequestTemplateStore persists saved request templates as JSON under the
// data directory.
type RequestTemplateStore struct {
	dataDir string
}

// NewRequestTemplateStore returns a template repository rooted at dataDir.
func NewRequestTemplateStore(dataDir string) *RequestTemplateStore {
	return &RequestTemplateStore{dataDir: dataDir}
}

// Path returns the backing request_templates.json path.
func (s *RequestTemplateStore) Path() string {
	return filepath.Join(s.dataDir, "request_templates.json")
}

type requestTemplateFile struct {
	Templates []entity.RequestTemplate `json:"templates"`
}

// Load reads request_templates.json; a missing file means no templates.
func (s *RequestTemplateStore) Load() ([]entity.RequestTemplate, error) {
	data, err := os.ReadFile(s.Path())
	if errors.Is(err, os.ErrNotExist) {
		return []entity.RequestTemplate{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read request templates: %w", err)
	}
	var payload requestTemplateFile
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("parse %s: %w", s.Path(), err)
	}
	if payload.Templates == nil {
		payload.Templates = []entity.RequestTemplate{}
	}
	return payload.Templates, nil
}

// Save atomically writes request_templates.json.
func (s *RequestTemplateStore) Save(templates []entity.RequestTemplate) error {
	if templates == nil {
		templates = []entity.RequestTemplate{}
	}
	if err := os.MkdirAll(s.dataDir, 0o755); err != nil {
		return err
	}
	body, err := json.MarshalIndent(requestTemplateFile{Templates: templates}, "", "  ")
	if err != nil {
		return err
	}
	body = append(body, '\n')
	path := s.Path()
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, body, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
