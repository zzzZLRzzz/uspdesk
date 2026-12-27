package tlsconfig_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"uspdesk/internal/platform/tlsconfig"
)

func writeCert(t *testing.T, dir string) (certPath, keyPath string) {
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

func TestServerConfig(t *testing.T) {
	dir := t.TempDir()
	certPath, keyPath := writeCert(t, dir)
	cfg, err := tlsconfig.Server(tlsconfig.Options{
		CertFile:          certPath,
		KeyFile:           keyPath,
		ClientCAFile:      certPath,
		RequireClientCert: true,
		MinVersion:        "1.3",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MinVersion != tls.VersionTLS13 || cfg.ClientAuth != tls.RequireAndVerifyClientCert || len(cfg.Certificates) != 1 || cfg.ClientCAs == nil {
		t.Fatalf("unexpected server TLS config: %+v", cfg)
	}
}

func TestClientConfig(t *testing.T) {
	dir := t.TempDir()
	certPath, keyPath := writeCert(t, dir)
	cfg, err := tlsconfig.Client(tlsconfig.Options{CertFile: certPath, KeyFile: keyPath, MinVersion: "1.2"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MinVersion != tls.VersionTLS12 || len(cfg.Certificates) != 1 {
		t.Fatalf("unexpected client TLS config: %+v", cfg)
	}
}

func TestInvalidConfigs(t *testing.T) {
	dir := t.TempDir()
	certPath, keyPath := writeCert(t, dir)
	cases := []struct {
		name string
		opts tlsconfig.Options
	}{
		{"missing files", tlsconfig.Options{CertFile: filepath.Join(dir, "nope.crt"), KeyFile: keyPath}},
		{"bad min version", tlsconfig.Options{CertFile: certPath, KeyFile: keyPath, MinVersion: "1.0"}},
		{"mTLS missing client CA", tlsconfig.Options{CertFile: certPath, KeyFile: keyPath, ClientCAFile: filepath.Join(dir, "nope-ca.crt"), RequireClientCert: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := tlsconfig.Server(tc.opts); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}
