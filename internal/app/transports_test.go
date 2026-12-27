package app

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"io"
	"log/slog"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"uspdesk/internal/config"
	"uspdesk/internal/entity"
	"uspdesk/internal/repo/memory"
	"uspdesk/internal/transport"
	"uspdesk/internal/usecase/usp"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
}

func writeTestCert(t *testing.T, dir string) (certPath, keyPath string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "uspdesk-test"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
		DNSNames:              []string{"localhost"},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPath = filepath.Join(dir, "server.crt")
	keyPath = filepath.Join(dir, "server.key")
	if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		t.Fatal(err)
	}
	return certPath, keyPath
}

func TestWSSAndMQTTSWithMockAgents(t *testing.T) {
	dataDir := t.TempDir()
	certPath, keyPath := writeTestCert(t, dataDir)

	cfg := config.Default()
	cfg.Controller.EndpointID = "self::test-controller"
	cfg.Server.Transports.WS.Enabled = false
	cfg.Server.Transports.MQTT.Enabled = false
	wss := &cfg.Server.Transports.WSS
	wss.Enabled = true
	wss.Listen = "127.0.0.1:0"
	wss.TLS.CertFile = certPath
	wss.TLS.KeyFile = keyPath
	wss.TLS.ClientCAFile = certPath
	wss.TLS.RequireClientCert = true
	mqtts := &cfg.Server.Transports.MQTTS
	mqtts.Enabled = true
	mqtts.Listen = "127.0.0.1:0"
	mqtts.TLS.CertFile = certPath
	mqtts.TLS.KeyFile = keyPath
	mqtts.TLS.ClientCAFile = certPath
	mqtts.TLS.RequireClientCert = true
	if err := cfg.Validate(); err != nil {
		t.Fatalf("invalid test config: %v", err)
	}

	logger := testLogger()
	registry := transport.NewRegistry()
	ctrl := usp.New(cfg.Controller.EndpointID, usp.Options{
		Logger:     logger,
		Sessions:   memory.NewSessionStore(),
		History:    memory.NewHistoryStore(),
		Transports: registry,
	})
	tr, err := startTransports(cfg, dataDir, ctrl, registry, logger)
	if err != nil {
		t.Fatalf("startTransports: %v", err)
	}
	defer tr.close()
	tr.serve(make(chan error, 2))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startMockAgents(ctx, cfg, dataDir, tr, logger)

	deadline := time.Now().Add(8 * time.Second)
	var devices []entity.Device
	for time.Now().Before(deadline) {
		devices = ctrl.ListDevices()
		ready := len(devices) == 2
		for _, d := range devices {
			if !d.LongConnStatus || !d.MTPConnStatus || !d.Secure {
				ready = false
			}
		}
		if ready {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(devices) != 2 {
		t.Fatalf("expected 2 TLS mock devices, got %+v", devices)
	}
	seen := map[entity.ConnType]bool{}
	for _, d := range devices {
		if !d.LongConnStatus || !d.MTPConnStatus || !d.Secure {
			t.Fatalf("unexpected device state: %+v", d)
		}
		seen[d.ConnType] = true
	}
	if !seen[entity.ConnTypeWS] || !seen[entity.ConnTypeMQTT] {
		t.Fatalf("missing TLS sessions: %+v", devices)
	}

	_, wssID, _, mqttsID := mockAgentIDs(cfg.MockAgent.EndpointID)
	entry, err := ctrl.SendRequest(ctx, entity.ConnTypeWS, wssID, "get", json.RawMessage(`{"param_paths":["Device.DeviceInfo."]}`), 3*time.Second)
	if err != nil || entry == nil || !entry.OK {
		t.Fatalf("wss request failed: entry=%+v err=%v", entry, err)
	}
	entry, err = ctrl.SendRequest(ctx, entity.ConnTypeMQTT, mqttsID, "get", json.RawMessage(`{"param_paths":["Device.DeviceInfo."]}`), 3*time.Second)
	if err != nil || entry == nil || !entry.OK {
		t.Fatalf("mqtts request failed: entry=%+v err=%v", entry, err)
	}
}

func TestDefaultConfigStartsFourMockAgents(t *testing.T) {
	dataDir := t.TempDir()
	cfg := config.Default()
	cfg.Controller.EndpointID = "self::test-controller"
	cfg.Server.Transports.WS.Listen = "127.0.0.1:0"
	cfg.Server.Transports.WSS.Listen = "127.0.0.1:0"
	cfg.Server.Transports.MQTT.Listen = "127.0.0.1:0"
	cfg.Server.Transports.MQTTS.Listen = "127.0.0.1:0"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("invalid default config: %v", err)
	}
	if err := ensureDefaultTLS(dataDir, cfg); err != nil {
		t.Fatalf("ensureDefaultTLS: %v", err)
	}
	certPath := filepath.Join(dataDir, config.DefaultTLSCertFile)
	keyPath := filepath.Join(dataDir, config.DefaultTLSKeyFile)
	for _, p := range []string{certPath, keyPath} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("default TLS file %s not generated: %v", p, err)
		}
	}

	logger := testLogger()
	registry := transport.NewRegistry()
	ctrl := usp.New(cfg.Controller.EndpointID, usp.Options{
		Logger:     logger,
		Sessions:   memory.NewSessionStore(),
		History:    memory.NewHistoryStore(),
		Transports: registry,
	})
	tr, err := startTransports(cfg, dataDir, ctrl, registry, logger)
	if err != nil {
		t.Fatalf("startTransports: %v", err)
	}
	defer tr.close()
	tr.serve(make(chan error, 4))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startMockAgents(ctx, cfg, dataDir, tr, logger)

	wsID, wssID, mqttID, mqttsID := mockAgentIDs(cfg.MockAgent.EndpointID)
	want := map[string]entity.ConnType{wsID: entity.ConnTypeWS, wssID: entity.ConnTypeWS, mqttID: entity.ConnTypeMQTT, mqttsID: entity.ConnTypeMQTT}
	deadline := time.Now().Add(8 * time.Second)
	var devices []entity.Device
	for time.Now().Before(deadline) {
		devices = ctrl.ListDevices()
		ready := len(devices) == 4
		for _, d := range devices {
			if !d.LongConnStatus || !d.MTPConnStatus {
				ready = false
			}
		}
		if ready {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(devices) != 4 {
		t.Fatalf("expected 4 mock devices, got %+v", devices)
	}
	for _, d := range devices {
		wantType, ok := want[d.EndpointID]
		if !ok || d.ConnType != wantType || !d.LongConnStatus || !d.MTPConnStatus {
			t.Fatalf("unexpected device state: %+v", d)
		}
		if secure := d.EndpointID == wssID || d.EndpointID == mqttsID; d.Secure != secure {
			t.Fatalf("device %s secure=%t, want %t", d.EndpointID, d.Secure, secure)
		}
	}
}

func TestTransportsFailOnMissingCertificate(t *testing.T) {
	cfg := config.Default()
	cfg.Server.Transports.WS.Enabled = false
	cfg.Server.Transports.MQTT.Enabled = false
	cfg.Server.Transports.WSS.Enabled = true
	cfg.Server.Transports.WSS.Listen = "127.0.0.1:0"
	cfg.Server.Transports.WSS.TLS.CertFile = filepath.Join(t.TempDir(), "missing.crt")
	cfg.Server.Transports.WSS.TLS.KeyFile = filepath.Join(t.TempDir(), "missing.key")

	registry := transport.NewRegistry()
	ctrl := usp.New("self::test-controller", usp.Options{
		Logger:     testLogger(),
		Sessions:   memory.NewSessionStore(),
		History:    memory.NewHistoryStore(),
		Transports: registry,
	})
	if _, err := startTransports(cfg, t.TempDir(), ctrl, registry, testLogger()); err == nil {
		t.Fatal("expected missing certificate to fail startup")
	}
}
