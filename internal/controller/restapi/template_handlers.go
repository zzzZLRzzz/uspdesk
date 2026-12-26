package restapi

import (
	"encoding/json"
	"io"
	"net/http"

	"uspdesk/internal/entity"
)

type templateRequest struct {
	Name string `json:"name"`
	Op   string `json:"op"`
	Args string `json:"args"`
}

func decodeTemplateRequest(r *http.Request) (templateRequest, bool) {
	var body templateRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, 4<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		return templateRequest{}, false
	}
	return body, true
}

func (s *Server) handleListTemplates(w http.ResponseWriter, _ *http.Request) {
	list, err := s.opts.Templates.List()
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	if list == nil {
		list = []entity.RequestTemplate{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"templates": list})
}

func (s *Server) handleCreateTemplate(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeTemplateRequest(r)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	tpl, err := s.opts.Templates.Create(body.Name, body.Op, body.Args)
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"template": tpl})
}

func (s *Server) handleUpdateTemplate(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeTemplateRequest(r)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	tpl, err := s.opts.Templates.Update(r.PathValue("id"), body.Name, body.Op, body.Args)
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"template": tpl})
}

func (s *Server) handleDeleteTemplate(w http.ResponseWriter, r *http.Request) {
	if err := s.opts.Templates.Delete(r.PathValue("id")); err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
