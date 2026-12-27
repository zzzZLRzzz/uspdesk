// Package tlsconfig loads certificate files into crypto/tls configurations for
// the WSS and MQTTS transports.
package tlsconfig

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
	"strings"
)

// Options mirrors the TLS block in config.yaml with file paths already
// resolved by the caller.
type Options struct {
	CertFile          string
	KeyFile           string
	ClientCAFile      string
	RequireClientCert bool
	MinVersion        string
}

// Server builds a TLS server configuration. Client certificates are requested
// and verified against ClientCAFile when RequireClientCert is set.
func Server(opts Options) (*tls.Config, error) {
	cert, err := tls.LoadX509KeyPair(opts.CertFile, opts.KeyFile)
	if err != nil {
		return nil, fmt.Errorf("load TLS certificate/key (%s, %s): %w", opts.CertFile, opts.KeyFile, err)
	}
	minVersion, err := parseMinVersion(opts.MinVersion)
	if err != nil {
		return nil, err
	}
	cfg := &tls.Config{
		MinVersion:   minVersion,
		Certificates: []tls.Certificate{cert},
	}
	if opts.RequireClientCert {
		caPEM, err := os.ReadFile(opts.ClientCAFile)
		if err != nil {
			return nil, fmt.Errorf("read TLS client CA (%s): %w", opts.ClientCAFile, err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(caPEM) {
			return nil, fmt.Errorf("parse TLS client CA (%s): no certificates found", opts.ClientCAFile)
		}
		cfg.ClientCAs = pool
		cfg.ClientAuth = tls.RequireAndVerifyClientCert
	}
	return cfg, nil
}

// Client builds a TLS client configuration for the controller's loopback
// MQTT client and the built-in mock agents. Those connections stay on the
// local host, so certificate verification is skipped; the server certificate
// still encrypts the link and the same key pair is presented when mTLS is
// enabled.
func Client(opts Options) (*tls.Config, error) {
	minVersion, err := parseMinVersion(opts.MinVersion)
	if err != nil {
		return nil, err
	}
	cfg := &tls.Config{
		MinVersion:         minVersion,
		InsecureSkipVerify: true, //nolint:gosec // loopback-only client (controller internal MQTT client and mock agents)
	}
	if opts.CertFile != "" && opts.KeyFile != "" {
		cert, err := tls.LoadX509KeyPair(opts.CertFile, opts.KeyFile)
		if err != nil {
			return nil, fmt.Errorf("load TLS client certificate/key (%s, %s): %w", opts.CertFile, opts.KeyFile, err)
		}
		cfg.Certificates = []tls.Certificate{cert}
	}
	return cfg, nil
}

func parseMinVersion(v string) (uint16, error) {
	switch strings.TrimSpace(v) {
	case "", "1.2":
		return tls.VersionTLS12, nil
	case "1.3":
		return tls.VersionTLS13, nil
	default:
		return 0, fmt.Errorf("unsupported TLS min_version %q (use 1.2 or 1.3)", v)
	}
}
