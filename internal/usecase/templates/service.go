// Package templates implements saved Device Debug request templates.
package templates

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"uspdesk/internal/entity"
	"uspdesk/internal/usp/msg"
)

const maxNameLength = 80

var validOps = map[string]bool{
	"get": true, "get_supported_dm": true, "get_instances": true, "get_supported_protocol": true,
	"set": true, "add": true, "delete": true, "operate": true,
}

// Repository persists the request template list.
type Repository interface {
	Load() ([]entity.RequestTemplate, error)
	Save(templates []entity.RequestTemplate) error
}

// Service manages request templates backed by a repository.
type Service struct {
	mu   sync.Mutex
	repo Repository
}

// New returns a template service backed by repo.
func New(repo Repository) *Service {
	return &Service{repo: repo}
}

// List returns all saved templates.
func (s *Service) List() ([]entity.RequestTemplate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.repo.Load()
	if err != nil {
		return nil, err
	}
	if list == nil {
		list = []entity.RequestTemplate{}
	}
	return list, nil
}

// Create validates and persists a new request template.
func (s *Service) Create(name, op, args string) (entity.RequestTemplate, error) {
	name, op, args, err := normalizeInput(name, op, args)
	if err != nil {
		return entity.RequestTemplate{}, err
	}
	id, err := newID()
	if err != nil {
		return entity.RequestTemplate{}, err
	}
	now := time.Now().UTC()
	tpl := entity.RequestTemplate{
		ID:        id,
		Name:      name,
		Op:        op,
		Args:      args,
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.repo.Load()
	if err != nil {
		return entity.RequestTemplate{}, err
	}
	list = append(list, tpl)
	if err := s.repo.Save(list); err != nil {
		return entity.RequestTemplate{}, err
	}
	return tpl, nil
}

// Update replaces the name, operation and args of an existing template.
func (s *Service) Update(id, name, op, args string) (entity.RequestTemplate, error) {
	name, op, args, err := normalizeInput(name, op, args)
	if err != nil {
		return entity.RequestTemplate{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.repo.Load()
	if err != nil {
		return entity.RequestTemplate{}, err
	}
	for i := range list {
		if list[i].ID != id {
			continue
		}
		list[i].Name = name
		list[i].Op = op
		list[i].Args = args
		list[i].UpdatedAt = time.Now().UTC()
		if err := s.repo.Save(list); err != nil {
			return entity.RequestTemplate{}, err
		}
		return list[i], nil
	}
	return entity.RequestTemplate{}, &entity.RequestError{Status: 404, Message: "request template not found"}
}

// Delete removes one saved request template.
func (s *Service) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.repo.Load()
	if err != nil {
		return err
	}
	for i := range list {
		if list[i].ID == id {
			list = append(list[:i], list[i+1:]...)
			return s.repo.Save(list)
		}
	}
	return &entity.RequestError{Status: 404, Message: "request template not found"}
}

func normalizeInput(name, op, args string) (string, string, string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", "", "", &entity.ValidationError{Message: "template name must not be empty"}
	}
	if len([]rune(name)) > maxNameLength {
		return "", "", "", &entity.ValidationError{Message: "template name must be at most 80 characters"}
	}
	if !validOps[op] {
		return "", "", "", &entity.ValidationError{Message: "unsupported operation: " + op}
	}
	args = strings.TrimSpace(args)
	if args == "" {
		return "", "", "", &entity.ValidationError{Message: "arguments must not be empty"}
	}
	if !json.Valid([]byte(args)) {
		return "", "", "", &entity.ValidationError{Message: "arguments must be valid JSON"}
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(args), &obj); err != nil || obj == nil {
		if err == nil {
			err = errors.New("not an object")
		}
		return "", "", "", &entity.ValidationError{Message: "arguments must be a JSON object"}
	}
	// Validate with the same builder used when sending requests so invalid
	// templates are rejected at save time instead of when applied to a device.
	if _, _, err := msg.BuildRequest(op, json.RawMessage(args), "validate", "1.5"); err != nil {
		return "", "", "", &entity.ValidationError{Message: err.Error()}
	}
	return name, op, args, nil
}

func newID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return "tpl-" + hex.EncodeToString(b[:]), nil
}
