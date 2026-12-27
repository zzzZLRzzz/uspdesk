package restapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"uspdesk/internal/config"
	"uspdesk/internal/controller/restapi"
	"uspdesk/internal/entity"
	"uspdesk/internal/repo/logfile"
	"uspdesk/internal/repo/memory"
	"uspdesk/internal/repo/persistent/file"
	"uspdesk/internal/transport"
	"uspdesk/internal/usecase/settings"
	"uspdesk/internal/usecase/system"
	templatesusecase "uspdesk/internal/usecase/templates"
	"uspdesk/internal/usecase/usp"
)

func saveControllerID(t *testing.T, dir, endpointID string) {
	t.Helper()
	store := file.NewConfigStore(dir)
	cfg, err := store.LoadOrCreate()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Controller.EndpointID = endpointID
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
}

func loadControllerID(t *testing.T, dir string) string {
	t.Helper()
	cfg, err := file.NewConfigStore(dir).LoadOrCreate()
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Controller.EndpointID
}

func newTestAPI(t *testing.T, dir, endpointID string) *httptest.Server {
	t.Helper()
	store := file.NewConfigStore(dir)
	cfg, err := store.LoadOrCreate()
	if err != nil {
		t.Fatal(err)
	}
	if endpointID != "" && cfg.Controller.EndpointID != endpointID {
		cfg.Controller.EndpointID = endpointID
		if err := store.Save(cfg); err != nil {
			t.Fatal(err)
		}
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	registry := transport.NewRegistry()
	uspSvc := usp.New(cfg.Controller.EndpointID, usp.Options{
		Logger:     log,
		Sessions:   memory.NewSessionStore(),
		History:    memory.NewHistoryStore(),
		Transports: registry,
	})
	settingsSvc := settings.New(store)
	systemSvc := system.New(system.Options{
		Version:          "test",
		EndpointID:       cfg.Controller.EndpointID,
		UIAddr:           "127.0.0.1:12345",
		MockAgentEnabled: true,
		DataDir:          dir,
		ConfigPath:       store.Path(),
		Transports: []entity.TransportStatus{{
			Type: entity.ConnTypeWS, Enabled: true, Listening: true,
			Listen: "0.0.0.0:8090", Path: "/usp",
			Endpoints: []entity.TransportEndpoint{
				{Scope: "loopback", URL: "ws://127.0.0.1:8090/usp"},
				{Scope: "lan", URL: "ws://192.0.2.10:8090/usp"},
			},
		}},
	}, logfile.New(filepath.Join(dir, "logs", "uspdesk.log")))
	webFS := fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("<!doctype html><title>uspdesk-test</title>")},
	}
	srv, err := restapi.New(restapi.Options{
		Devices:   uspSvc,
		Settings:  settingsSvc,
		System:    systemSvc,
		Templates: templatesusecase.New(file.NewRequestTemplateStore(dir)),
		WebFS:     webFS,
	})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	return ts
}

func TestStatusAndIdentityEditing(t *testing.T) {
	dir := t.TempDir()
	endpointID := "self::test-controller"
	saveControllerID(t, dir, endpointID)
	ts := newTestAPI(t, dir, endpointID)
	client := ts.Client()

	// The embedded page is served directly without any bootstrap token.
	resp, err := client.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "uspdesk-test") {
		t.Fatalf("index status=%d body=%q", resp.StatusCode, body)
	}

	resp, err = client.Get(ts.URL + "/api/status")
	if err != nil {
		t.Fatal(err)
	}
	var st map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || st["controller_id"] != endpointID || st["plaintext"] != true {
		t.Fatalf("unexpected status: code=%d body=%+v", resp.StatusCode, st)
	}
	transports, ok := st["transports"].([]any)
	if !ok || len(transports) != 1 {
		t.Fatalf("status should report transports: %+v", st["transports"])
	}
	wsStatus, _ := transports[0].(map[string]any)
	if wsStatus["type"] != "ws" || wsStatus["listen"] != "0.0.0.0:8090" {
		t.Fatalf("unexpected ws transport status: %+v", wsStatus)
	}
	endpoints, _ := wsStatus["endpoints"].([]any)
	if len(endpoints) != 2 {
		t.Fatalf("expected loopback + lan endpoints, got %+v", wsStatus["endpoints"])
	}

	// Devices list is empty initially.
	resp, err = client.Get(ts.URL + "/api/devices")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || strings.TrimSpace(string(body)) != `{"devices":[]}` {
		t.Fatalf("devices body=%q code=%d", body, resp.StatusCode)
	}

	// Unknown device on request path -> 404 from controller.
	reqBody := bytes.NewBufferString(`{"mtp_type":"ws","op":"get","args":{"param_paths":["Device."]}}`)
	resp, err = client.Post(ts.URL+"/api/devices/nope/requests", "application/json", reqBody)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound || !strings.Contains(string(body), "device not found") {
		t.Fatalf("unknown device response code=%d body=%q", resp.StatusCode, body)
	}

	// Identity can be edited through the API; invalid values explain the reason.
	put := func(id string) (int, string) {
		req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/identity", strings.NewReader(`{"endpoint_id":`+mustJSON(id)+`}`))
		req.Header.Set("Content-Type", "application/json")
		r, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = r.Body.Close() }()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, string(b)
	}
	if code, body := put("bad id"); code != http.StatusBadRequest || !strings.Contains(body, "format") {
		t.Fatalf("invalid identity: code=%d body=%s", code, body)
	}
	if got := loadControllerID(t, dir); got != endpointID {
		t.Fatalf("config.yaml identity changed after rejected edit: %q", got)
	}
	code, putBody := put("self::edited-controller")
	if code != http.StatusOK || !strings.Contains(putBody, `"restart_required":true`) {
		t.Fatalf("valid identity edit failed: code=%d body=%s", code, putBody)
	}
	if got := loadControllerID(t, dir); got != "self::edited-controller" {
		t.Fatalf("config.yaml identity not updated, got %q", got)
	}
	// GET identity returns the saved value from disk.
	resp, err = client.Get(ts.URL + "/api/identity")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if !strings.Contains(string(body), "self::edited-controller") {
		t.Fatalf("GET identity body=%q", body)
	}
}

func TestConfigEditingWS(t *testing.T) {
	dir := t.TempDir()
	saveControllerID(t, dir, "self::test-controller")
	if _, err := file.NewConfigStore(dir).LoadOrCreate(); err != nil {
		t.Fatal(err)
	}
	ts := newTestAPI(t, dir, "self::test-controller")
	client := ts.Client()

	do := func(method, path, body string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}

	// GET returns the config saved on disk.
	code, body := do(http.MethodGet, "/api/config", "")
	if code != http.StatusOK {
		t.Fatalf("GET config code=%d body=%s", code, body)
	}
	var cfg config.Config
	if err := json.Unmarshal([]byte(body), &cfg); err != nil {
		t.Fatalf("decode config: %v", err)
	}
	if cfg.Server.Transports.WS.Listen != "0.0.0.0:8080" || cfg.Server.Transports.WS.Path != "/usp" {
		t.Fatalf("unexpected ws transport config: %+v", cfg.Server.Transports.WS)
	}

	// Invalid listening address is rejected and leaves config.yaml untouched.
	bad := `{"enabled":true,"listen":"not-an-address","path":"/usp","ping_interval_seconds":20,"pong_timeout_seconds":60,"single_session_policy":"replace"}`
	code, body = do(http.MethodPut, "/api/config/transports/ws", bad)
	if code != http.StatusBadRequest || !strings.Contains(body, "listen") {
		t.Fatalf("invalid ws listen should be 400: code=%d body=%s", code, body)
	}
	if saved, _ := file.NewConfigStore(dir).LoadOrCreate(); saved.Server.Transports.WS.Listen != "0.0.0.0:8080" {
		t.Fatalf("config.yaml changed after rejected update: %+v", saved.Server.Transports.WS)
	}

	// Unknown JSON fields are rejected.
	unknown := `{"enabled":true,"listen":"0.0.0.0:19090","path":"/usp","ping_interval_seconds":20,"pong_timeout_seconds":60,"single_session_policy":"replace","bogus":1}`
	if code, body = do(http.MethodPut, "/api/config/transports/ws", unknown); code != http.StatusBadRequest {
		t.Fatalf("unknown field should be 400: code=%d body=%s", code, body)
	}

	// Valid update is persisted and flagged restart_required.
	good := `{"enabled":true,"listen":"0.0.0.0:19090","path":"/usp2","ping_interval_seconds":25,"pong_timeout_seconds":70,"single_session_policy":"reject"}`
	code, body = do(http.MethodPut, "/api/config/transports/ws", good)
	if code != http.StatusOK || !strings.Contains(body, `"restart_required":true`) || !strings.Contains(body, "0.0.0.0:19090") {
		t.Fatalf("valid ws update failed: code=%d body=%s", code, body)
	}
	saved, err := file.NewConfigStore(dir).LoadOrCreate()
	if err != nil {
		t.Fatal(err)
	}
	ws := saved.Server.Transports.WS
	if ws.Listen != "0.0.0.0:19090" || ws.Path != "/usp2" || ws.PingIntervalSeconds != 25 || ws.PongTimeoutSeconds != 70 || ws.SingleSessionPolicy != "reject" {
		t.Fatalf("ws transport not persisted: %+v", ws)
	}
	// GET reflects the saved values.
	_, body = do(http.MethodGet, "/api/config", "")
	if !strings.Contains(body, "0.0.0.0:19090") {
		t.Fatalf("GET config does not reflect saved values: %s", body)
	}
}

func TestConfigEditingMQTT(t *testing.T) {
	dir := t.TempDir()
	saveControllerID(t, dir, "self::test-controller")
	if _, err := file.NewConfigStore(dir).LoadOrCreate(); err != nil {
		t.Fatal(err)
	}
	ts := newTestAPI(t, dir, "self::test-controller")
	client := ts.Client()

	do := func(method, path, body string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}

	code, body := do(http.MethodGet, "/api/config", "")
	if code != http.StatusOK {
		t.Fatalf("GET config code=%d body=%s", code, body)
	}
	var cfg config.Config
	if err := json.Unmarshal([]byte(body), &cfg); err != nil {
		t.Fatalf("decode config: %v", err)
	}
	if cfg.Server.Transports.MQTT.Listen != "0.0.0.0:1883" || cfg.Server.Transports.MQTT.KeepAliveSeconds != 30 {
		t.Fatalf("unexpected mqtt transport config: %+v", cfg.Server.Transports.MQTT)
	}

	// Invalid settings are rejected and leave config.yaml untouched.
	for _, bad := range []string{
		`{"enabled":true,"listen":"not-an-address","keepalive_seconds":30}`,
		`{"enabled":true,"listen":"0.0.0.0:18830","keepalive_seconds":0}`,
	} {
		code, body = do(http.MethodPut, "/api/config/transports/mqtt", bad)
		if code != http.StatusBadRequest {
			t.Fatalf("invalid mqtt config accepted: code=%d body=%s req=%s", code, body, bad)
		}
	}
	if saved, _ := file.NewConfigStore(dir).LoadOrCreate(); saved.Server.Transports.MQTT.Listen != "0.0.0.0:1883" {
		t.Fatalf("config.yaml changed after rejected update: %+v", saved.Server.Transports.MQTT)
	}

	// Unknown JSON fields are rejected.
	unknown := `{"enabled":true,"listen":"0.0.0.0:18830","keepalive_seconds":30,"bogus":1}`
	if code, body = do(http.MethodPut, "/api/config/transports/mqtt", unknown); code != http.StatusBadRequest {
		t.Fatalf("unknown field should be 400: code=%d body=%s", code, body)
	}

	// Valid update is persisted and flagged restart_required.
	good := `{"enabled":true,"listen":"0.0.0.0:18830","keepalive_seconds":45}`
	code, body = do(http.MethodPut, "/api/config/transports/mqtt", good)
	if code != http.StatusOK || !strings.Contains(body, `"restart_required":true`) || !strings.Contains(body, "0.0.0.0:18830") {
		t.Fatalf("valid mqtt update failed: code=%d body=%s", code, body)
	}
	saved, err := file.NewConfigStore(dir).LoadOrCreate()
	if err != nil {
		t.Fatal(err)
	}
	mqtt := saved.Server.Transports.MQTT
	if mqtt.Listen != "0.0.0.0:18830" || mqtt.KeepAliveSeconds != 45 {
		t.Fatalf("mqtt transport not persisted: %+v", mqtt)
	}
	_, body = do(http.MethodGet, "/api/config", "")
	if !strings.Contains(body, "0.0.0.0:18830") {
		t.Fatalf("GET config does not reflect saved values: %s", body)
	}
}

func TestLogsTail(t *testing.T) {
	dir := t.TempDir()
	saveControllerID(t, dir, "self::test-controller")
	ts := newTestAPI(t, dir, "self::test-controller")
	client := ts.Client()

	get := func(limit string) (int, []string, string) {
		t.Helper()
		resp, err := client.Get(ts.URL + "/api/logs?limit=" + limit)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		var body struct {
			Path  string   `json:"path"`
			Lines []string `json:"lines"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, body.Lines, body.Path
	}

	code, lines, path := get("2")
	if code != http.StatusOK || lines == nil || len(lines) != 0 {
		t.Fatalf("missing log should return empty lines: code=%d lines=%#v path=%s", code, lines, path)
	}
	if path != filepath.Join(dir, "logs", "uspdesk.log") {
		t.Fatalf("unexpected log path: %s", path)
	}

	if err := os.MkdirAll(filepath.Join(dir, "logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	content := "2026-12-18T21:00:00.000+08:00 INFO \"line 1\"\n2026-12-18T21:00:01.000+08:00 WARN \"line 2\"\n2026-12-18T21:00:02.000+08:00 ERROR \"line 3\"\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	code, lines, _ = get("2")
	if code != http.StatusOK || len(lines) != 2 || !strings.Contains(lines[0], "line 2") || !strings.Contains(lines[1], "line 3") {
		t.Fatalf("unexpected tail: code=%d lines=%#v", code, lines)
	}
	_, lines, _ = get("10")
	if len(lines) != 3 || !strings.Contains(lines[0], "line 1") {
		t.Fatalf("all lines expected: %#v", lines)
	}
}

func TestRequestTemplateAPI(t *testing.T) {
	dir := t.TempDir()
	saveControllerID(t, dir, "self::test-controller")
	if _, err := file.NewConfigStore(dir).LoadOrCreate(); err != nil {
		t.Fatal(err)
	}
	ts := newTestAPI(t, dir, "self::test-controller")
	client := ts.Client()

	do := func(method, path, body string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}

	code, body := do(http.MethodGet, "/api/request-templates", "")
	if code != http.StatusOK || !strings.Contains(body, `"templates":[]`) {
		t.Fatalf("initial list: code=%d body=%s", code, body)
	}
	code, body = do(http.MethodPost, "/api/request-templates", `{"name":" ","op":"get","args":"{}"}`)
	if code != http.StatusBadRequest {
		t.Fatalf("empty name accepted: code=%d body=%s", code, body)
	}
	code, body = do(http.MethodPost, "/api/request-templates", `{"name":"Read WiFi","op":"get","args":"{\"param_paths\":[\"Device.WiFi.\"]}"}`)
	if code != http.StatusCreated {
		t.Fatalf("create failed: code=%d body=%s", code, body)
	}
	var created struct {
		Template entity.RequestTemplate `json:"template"`
	}
	if err := json.Unmarshal([]byte(body), &created); err != nil || created.Template.ID == "" {
		t.Fatalf("decode created: %v body=%s", err, body)
	}
	code, body = do(http.MethodGet, "/api/request-templates", "")
	if code != http.StatusOK || !strings.Contains(body, "Read WiFi") {
		t.Fatalf("list after create: code=%d body=%s", code, body)
	}
	code, body = do(http.MethodPost, "/api/request-templates", `{"name":"Bad Get","op":"get","args":"{}"}`)
	if code != http.StatusBadRequest {
		t.Fatalf("invalid get args accepted: code=%d body=%s", code, body)
	}
	code, body = do(http.MethodPut, "/api/request-templates/"+created.Template.ID, `{"name":"Read all","op":"get_supported_dm","args":"{\"obj_paths\":[\"Device.\"]}"}`)
	if code != http.StatusOK || !strings.Contains(body, "Read all") || !strings.Contains(body, "get_supported_dm") {
		t.Fatalf("update failed: code=%d body=%s", code, body)
	}
	code, body = do(http.MethodPut, "/api/request-templates/missing", `{"name":"x","op":"get","args":"{\"param_paths\":[\"Device.WiFi.\"]}"}`)
	if code != http.StatusNotFound {
		t.Fatalf("missing update: code=%d body=%s", code, body)
	}
	code, body = do(http.MethodDelete, "/api/request-templates/"+created.Template.ID, "")
	if code != http.StatusOK {
		t.Fatalf("delete failed: code=%d body=%s", code, body)
	}
	code, body = do(http.MethodGet, "/api/request-templates", "")
	if code != http.StatusOK || !strings.Contains(body, `"templates":[]`) {
		t.Fatalf("list after delete: code=%d body=%s", code, body)
	}
	if _, err := os.Stat(filepath.Join(dir, "request_templates.json")); err != nil {
		t.Fatalf("request_templates.json not persisted: %v", err)
	}
}

func mustJSON(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
