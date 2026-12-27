//go:build smoke

package app_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"uspdesk/internal/repo/persistent/file"
)

// smokeTransportStatus mirrors the /api/status transport entries.
type smokeTransportStatus struct {
	Type      string `json:"type"`
	Secure    bool   `json:"secure"`
	Enabled   bool   `json:"enabled"`
	Listening bool   `json:"listening"`
	Listen    string `json:"listen"`
	Path      string `json:"path"`
	Topic     string `json:"topic"`
	Endpoints []struct {
		Scope string `json:"scope"`
		URL   string `json:"url"`
	} `json:"endpoints"`
}

// TestSmoke runs the built uspdesk binary end to end: startup, embedded page,
// mock agent connection, request/history/trace APIs, logs, identity and config
// validation. Run it through `make smoke`.
func TestSmoke(t *testing.T) {
	bin := os.Getenv("USPDESK_BIN")
	if bin == "" {
		t.Fatal("USPDESK_BIN is required; run `make smoke`")
	}
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	outputPath := filepath.Join(root, "stdout.log")
	output, err := os.Create(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()

	// Bind the four transports on ephemeral loopback ports so the smoke test
	// can run concurrently without depending on the default 8080/8443 listeners.
	store := file.NewConfigStore(dataDir)
	cfg, err := store.LoadOrCreate()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Server.Transports.WS.Listen = "127.0.0.1:0"
	cfg.Server.Transports.WSS.Listen = "127.0.0.1:0"
	cfg.Server.Transports.MQTT.Listen = "127.0.0.1:0"
	cfg.Server.Transports.MQTTS.Listen = "127.0.0.1:0"
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(bin, "--data-dir", dataDir, "--no-browser")
	cmd.Stdout = output
	cmd.Stderr = output
	if err := cmd.Start(); err != nil {
		t.Fatalf("start uspdesk: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})

	urlRe := regexp.MustCompile(`http://127\.0\.0\.1:\d+/`)
	uiURL := ""
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		data, _ := os.ReadFile(outputPath)
		if m := urlRe.FindString(string(data)); m != "" {
			uiURL = m
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if uiURL == "" {
		data, _ := os.ReadFile(outputPath)
		t.Fatalf("ui url not printed; output:\n%s", data)
	}
	base := strings.TrimSuffix(uiURL, "/")
	t.Logf("UI URL: %s", uiURL)

	client := &http.Client{Timeout: 5 * time.Second}
	call := func(method, path, body string) (int, []byte) {
		t.Helper()
		var reader io.Reader
		if body != "" {
			reader = bytes.NewBufferString(body)
		}
		req, err := http.NewRequest(method, base+path, reader)
		if err != nil {
			t.Fatal(err)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("%s %s: read body: %v", method, path, err)
		}
		return resp.StatusCode, b
	}
	get := func(path string) (int, []byte) { return call(http.MethodGet, path, "") }
	postJSON := func(path, body string) (int, []byte) { return call(http.MethodPost, path, body) }
	putJSON := func(path, body string) (int, []byte) { return call(http.MethodPut, path, body) }

	// /api/status reports transports and endpoints.
	var status struct {
		Version      string                 `json:"version"`
		ControllerID string                 `json:"controller_id"`
		Transports   []smokeTransportStatus `json:"transports"`
	}
	code, body := get("/api/status")
	if code != http.StatusOK {
		t.Fatalf("/api/status code=%d body=%s", code, body)
	}
	if err := json.Unmarshal(body, &status); err != nil {
		t.Fatalf("decode status: %v body=%s", err, body)
	}
	if status.ControllerID == "" || len(status.Transports) != 4 {
		t.Fatalf("unexpected status: %+v", status)
	}
	var ws, wss, mqtt, mqtts *smokeTransportStatus
	for i := range status.Transports {
		t := &status.Transports[i]
		switch {
		case t.Type == "ws" && !t.Secure:
			ws = t
		case t.Type == "ws" && t.Secure:
			wss = t
		case t.Type == "mqtt" && !t.Secure:
			mqtt = t
		case t.Type == "mqtt" && t.Secure:
			mqtts = t
		}
	}
	if wss == nil || !wss.Enabled || !wss.Listening || wss.Path != "/usp" {
		t.Fatalf("unexpected wss transport status: %+v", wss)
	}
	if len(wss.Endpoints) == 0 || wss.Endpoints[0].Scope != "loopback" || !strings.HasPrefix(wss.Endpoints[0].URL, "wss://127.0.0.1:") {
		t.Fatalf("unexpected wss endpoints: %+v", wss.Endpoints)
	}
	if ws == nil || !ws.Enabled || !ws.Listening || ws.Path != "/usp" {
		t.Fatalf("unexpected ws transport status: %+v", ws)
	}
	if len(ws.Endpoints) == 0 || ws.Endpoints[0].Scope != "loopback" || !strings.HasPrefix(ws.Endpoints[0].URL, "ws://127.0.0.1:") {
		t.Fatalf("unexpected ws endpoints: %+v", ws.Endpoints)
	}
	if mqtts == nil || !mqtts.Enabled || !mqtts.Listening || mqtts.Topic != "usp/controller" {
		t.Fatalf("unexpected mqtts transport status: %+v", mqtts)
	}
	if len(mqtts.Endpoints) == 0 || mqtts.Endpoints[0].Scope != "loopback" || !strings.HasPrefix(mqtts.Endpoints[0].URL, "mqtts://127.0.0.1:") {
		t.Fatalf("unexpected mqtts endpoints: %+v", mqtts.Endpoints)
	}
	if mqtt == nil || !mqtt.Enabled || !mqtt.Listening || mqtt.Topic != "usp/controller" {
		t.Fatalf("unexpected mqtt transport status: %+v", mqtt)
	}
	if len(mqtt.Endpoints) == 0 || mqtt.Endpoints[0].Scope != "loopback" || !strings.HasPrefix(mqtt.Endpoints[0].URL, "mqtt://127.0.0.1:") {
		t.Fatalf("unexpected mqtt endpoints: %+v", mqtt.Endpoints)
	}

	// Wait for the four built-in mock agents to connect (one per transport).
	online := false
	deadline = time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		code, body = get("/api/devices")
		if code == http.StatusOK &&
			bytes.Count(body, []byte(`"mtp_conn_status":true`)) == 4 &&
			bytes.Count(body, []byte(`"long_conn_status":true`)) == 4 &&
			bytes.Contains(body, []byte("self::mock-cpe-001")) &&
			bytes.Contains(body, []byte("self::mock-cpe-002")) &&
			bytes.Contains(body, []byte("self::mock-cpe-003")) &&
			bytes.Contains(body, []byte("self::mock-cpe-004")) {
			online = true
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	if !online || bytes.Contains(body, []byte(`"is_mock"`)) || bytes.Contains(body, []byte(`"last_seen"`)) ||
		bytes.Count(body, []byte(`"secure":true`)) != 2 {
		t.Fatalf("mock agents did not connect over all four transports: %s", body)
	}

	// Embedded page and JS asset.
	code, html := get("/")
	assetRe := regexp.MustCompile(`/assets/[^"]+\.js`)
	asset := assetRe.FindString(string(html))
	if code != http.StatusOK || asset == "" {
		t.Fatalf("embedded page missing asset: code=%d html=%s", code, html)
	}
	code, assetBody := get(asset)
	if code != http.StatusOK || len(assetBody) == 0 {
		t.Fatalf("embedded asset %s code=%d bytes=%d", asset, code, len(assetBody))
	}

	const devicePath = "/api/devices/self%3A%3Amock-cpe-001/requests"
	const wssDevicePath = "/api/devices/self%3A%3Amock-cpe-002/requests"
	const mqttDevicePath = "/api/devices/self%3A%3Amock-cpe-003/requests"
	const mqttsDevicePath = "/api/devices/self%3A%3Amock-cpe-004/requests"

	// Get request/response over no_session_context; no raw hex is stored.
	code, body = postJSON(devicePath, `{"mtp_type":"ws","op":"get","args":{"param_paths":["Device.DeviceInfo.","Device.WiFi.Radio.*.Channel"]}}`)
	if code != http.StatusOK {
		t.Fatalf("get request failed: code=%d body=%s", code, body)
	}
	var entry map[string]any
	if err := json.Unmarshal(body, &entry); err != nil {
		t.Fatalf("decode get entry: %v", err)
	}
	if entry["ok"] != true || entry["status"] != "ok" {
		t.Fatalf("get not ok: %s", body)
	}
	if _, has := entry["request_hex"]; has {
		t.Fatalf("history entry must not include request_hex: %s", body)
	}
	if _, has := entry["response_hex"]; has {
		t.Fatalf("history entry must not include response_hex: %s", body)
	}
	reqJSON, _ := entry["request_json"].(string)
	respJSON, _ := entry["response_json"].(string)
	if reqJSON == "" || !strings.Contains(respJSON, "MockCorp") {
		t.Fatalf("unexpected get payloads: %s", body)
	}

	// GetSupportedDM.
	code, body = postJSON(devicePath, `{"mtp_type":"ws","op":"get_supported_dm","args":{"obj_paths":["Device."],"return_commands":true,"return_events":true,"return_params":true,"return_unique_key_sets":true}}`)
	if code != http.StatusOK || !bytes.Contains(body, []byte("Device.WiFi.Radio.")) || !bytes.Contains(body, []byte("GetStatistics()")) {
		t.Fatalf("get_supported_dm failed: code=%d body=%s", code, body)
	}

	// Get request over MQTT no_session_context.
	code, body = postJSON(mqttDevicePath, `{"mtp_type":"mqtt","op":"get","args":{"param_paths":["Device.DeviceInfo."]}}`)
	if code != http.StatusOK {
		t.Fatalf("mqtt get request failed: code=%d body=%s", code, body)
	}
	var mqttEntry map[string]any
	if err := json.Unmarshal(body, &mqttEntry); err != nil {
		t.Fatalf("decode mqtt get entry: %v", err)
	}
	mqttResp, _ := mqttEntry["response_json"].(string)
	if mqttEntry["ok"] != true || mqttEntry["status"] != "ok" || !strings.Contains(mqttResp, "MockCorp") {
		t.Fatalf("mqtt get not ok: %s", body)
	}

	// Get requests over WSS and MQTTS.
	for _, tc := range []struct{ path, mtpType string }{
		{wssDevicePath, "ws"},
		{mqttsDevicePath, "mqtt"},
	} {
		code, body = postJSON(tc.path, `{"mtp_type":"`+tc.mtpType+`","op":"get","args":{"param_paths":["Device.DeviceInfo."]}}`)
		if code != http.StatusOK {
			t.Fatalf("%s get request failed: code=%d body=%s", tc.path, code, body)
		}
		var tlsEntry map[string]any
		if err := json.Unmarshal(body, &tlsEntry); err != nil {
			t.Fatalf("decode %s get entry: %v", tc.path, err)
		}
		resp, _ := tlsEntry["response_json"].(string)
		if tlsEntry["ok"] != true || tlsEntry["status"] != "ok" || !strings.Contains(resp, "MockCorp") {
			t.Fatalf("%s TLS get not ok: %s", tc.path, body)
		}
	}

	// History and trace APIs.
	code, body = get("/api/history?limit=10")
	if code != http.StatusOK || !bytes.Contains(body, []byte(`"op":"get"`)) || !bytes.Contains(body, []byte(`"op":"get_supported_dm"`)) {
		t.Fatalf("history missing entries: code=%d body=%s", code, body)
	}
	code, body = get("/api/trace?limit=100")
	if code != http.StatusOK || !bytes.Contains(body, []byte(`"direction":"in"`)) || !bytes.Contains(body, []byte(`"direction":"out"`)) {
		t.Fatalf("trace missing entries: code=%d body=%s", code, body)
	}
	if !bytes.Contains(body, []byte(`"record_type":"websocket_connect"`)) || !bytes.Contains(body, []byte(`"record_type":"mqtt_connect"`)) {
		t.Fatalf("trace missing connect records: %s", body)
	}
	if bytes.Contains(body, []byte("raw_hex")) {
		t.Fatalf("trace must not include raw_hex: %s", body)
	}
	if !bytes.Contains(body, []byte(`"content_json"`)) {
		t.Fatalf("trace missing decoded content_json: %s", body)
	}

	// Log file API.
	code, body = get("/api/logs?limit=100")
	if code != http.StatusOK || !bytes.Contains(body, []byte("uspdesk started")) {
		t.Fatalf("logs API failed: code=%d body=%s", code, body)
	}

	// Identity and config editing through the API; identity lives in config.yaml.
	configPath := filepath.Join(dataDir, "config.yaml")
	configData, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(configData, []byte("controller:")) || !bytes.Contains(configData, []byte("endpoint_id: ")) {
		t.Fatalf("config.yaml missing controller identity: %s", configData)
	}
	code, body = putJSON("/api/identity", `{"endpoint_id":"self::smoke-controller"}`)
	if code != http.StatusOK || !bytes.Contains(body, []byte(`"restart_required":true`)) {
		t.Fatalf("identity update failed: code=%d body=%s", code, body)
	}
	configData, err = os.ReadFile(configPath)
	if err != nil || !bytes.Contains(configData, []byte("endpoint_id: self::smoke-controller")) {
		t.Fatalf("config.yaml identity not updated: err=%v data=%s", err, configData)
	}

	_, body = get("/api/config")
	if !bytes.Contains(body, []byte(`"transports"`)) {
		t.Fatalf("unexpected config: %s", body)
	}
	code, body = putJSON("/api/config/transports/ws", `{"enabled":true,"listen":"not-an-address","path":"/usp","ping_interval_seconds":20,"pong_timeout_seconds":60,"single_session_policy":"replace"}`)
	if code != http.StatusBadRequest {
		t.Fatalf("invalid ws config accepted: code=%d body=%s", code, body)
	}
	code, body = putJSON("/api/config/transports/ws", `{"enabled":true,"listen":"0.0.0.0:18090","path":"/usp2","ping_interval_seconds":25,"pong_timeout_seconds":70,"single_session_policy":"reject"}`)
	if code != http.StatusOK || !bytes.Contains(body, []byte(`"restart_required":true`)) {
		t.Fatalf("valid ws config rejected: code=%d body=%s", code, body)
	}
	code, body = putJSON("/api/config/transports/mqtt", `{"enabled":true,"listen":"not-an-address","keepalive_seconds":30}`)
	if code != http.StatusBadRequest {
		t.Fatalf("invalid mqtt config accepted: code=%d body=%s", code, body)
	}
	code, body = putJSON("/api/config/transports/mqtt", `{"enabled":true,"listen":"0.0.0.0:18830","keepalive_seconds":45}`)
	if code != http.StatusOK || !bytes.Contains(body, []byte(`"restart_required":true`)) {
		t.Fatalf("valid mqtt config rejected: code=%d body=%s", code, body)
	}
	code, body = putJSON("/api/config/transports/wss", `{"enabled":true,"listen":"0.0.0.0:18443","path":"/usp","ping_interval_seconds":20,"pong_timeout_seconds":60,"single_session_policy":"replace","tls":{"cert_file":"","key_file":"","client_ca_file":"","require_client_cert":false,"min_version":"1.2"}}`)
	if code != http.StatusBadRequest {
		t.Fatalf("wss without cert accepted: code=%d body=%s", code, body)
	}
	code, body = putJSON("/api/config/transports/mqtts", `{"enabled":true,"listen":"127.0.0.1:0","keepalive_seconds":30,"tls":{"cert_file":"certs/server.crt","key_file":"certs/server.key","client_ca_file":"","require_client_cert":false,"min_version":"1.2"}}`)
	if code != http.StatusOK || !bytes.Contains(body, []byte(`"restart_required":true`)) {
		t.Fatalf("valid mqtts config rejected: code=%d body=%s", code, body)
	}
	configData, err = os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"0.0.0.0:18090", "/usp2", "0.0.0.0:18830", "mqtts:", "certs/server.crt", "endpoint_id: self::smoke-controller"} {
		if !bytes.Contains(configData, []byte(want)) {
			t.Fatalf("config.yaml missing %q:\n%s", want, configData)
		}
	}
	t.Log("SMOKE_OK")
	fmt.Println("SMOKE_OK")
}
