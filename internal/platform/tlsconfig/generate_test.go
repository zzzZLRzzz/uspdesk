package tlsconfig_test

import (
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"uspdesk/internal/platform/tlsconfig"
)

func TestEnsureSelfSigned(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, "certs", "server.crt")
	keyPath := filepath.Join(dir, "certs", "server.key")
	if err := tlsconfig.EnsureSelfSigned(certPath, keyPath); err != nil {
		t.Fatalf("EnsureSelfSigned: %v", err)
	}

	serverCfg, err := tlsconfig.Server(tlsconfig.Options{CertFile: certPath, KeyFile: keyPath, MinVersion: "1.2"})
	if err != nil {
		t.Fatalf("load generated server TLS config: %v", err)
	}
	if len(serverCfg.Certificates) != 1 {
		t.Fatalf("expected one server certificate, got %d", len(serverCfg.Certificates))
	}
	clientCfg, err := tlsconfig.Client(tlsconfig.Options{CertFile: certPath, KeyFile: keyPath, MinVersion: "1.2"})
	if err != nil {
		t.Fatalf("load generated client TLS config: %v", err)
	}
	if len(clientCfg.Certificates) != 1 {
		t.Fatalf("expected one client certificate, got %d", len(clientCfg.Certificates))
	}

	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(certPEM)
	if block == nil {
		t.Fatal("generated certificate is not valid PEM")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	if !cert.IsCA || !slices.Contains(cert.ExtKeyUsage, x509.ExtKeyUsageServerAuth) || !slices.Contains(cert.ExtKeyUsage, x509.ExtKeyUsageClientAuth) {
		t.Fatalf("unexpected generated certificate usages: isCA=%t usages=%v", cert.IsCA, cert.ExtKeyUsage)
	}
	if !slices.Contains(cert.DNSNames, "localhost") {
		t.Fatalf("generated certificate missing localhost SAN: %v", cert.DNSNames)
	}

	keyBefore, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := tlsconfig.EnsureSelfSigned(certPath, keyPath); err != nil {
		t.Fatalf("second EnsureSelfSigned: %v", err)
	}
	certAfter, _ := os.ReadFile(certPath)
	keyAfter, _ := os.ReadFile(keyPath)
	if string(certAfter) != string(certPEM) || string(keyAfter) != string(keyBefore) {
		t.Fatal("EnsureSelfSigned overwrote existing certificate or key")
	}
}

func TestEnsureSelfSignedPartialPair(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, "server.crt")
	keyPath := filepath.Join(dir, "server.key")
	if err := os.WriteFile(certPath, []byte("existing"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := tlsconfig.EnsureSelfSigned(certPath, keyPath); err == nil {
		t.Fatal("expected error when only certificate exists")
	}
	if _, err := os.Stat(keyPath); !os.IsNotExist(err) {
		t.Fatalf("key should not be generated for a partial pair: %v", err)
	}
}
