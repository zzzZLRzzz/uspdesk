package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"uspdesk/internal/api"
	"uspdesk/internal/config"
	"uspdesk/internal/controller"
	"uspdesk/internal/endpointid"
	"uspdesk/internal/logging"
	"uspdesk/internal/mockagent"
	"uspdesk/internal/transport/ws"
	"uspdesk/web"

	"gopkg.in/natefinch/lumberjack.v2"
)

type RunOptions struct {
	DataDir   string
	NoBrowser bool
	NoMock    bool
	Version   string
}

func Run(parent context.Context, opts RunOptions) error {
	if opts.DataDir == "" {
		return errors.New("data dir is required")
	}
	if err := os.MkdirAll(filepath.Join(opts.DataDir, "logs"), 0o755); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	cfg, err := config.LoadOrCreate(opts.DataDir)
	if err != nil {
		return err
	}
	endpointID, err := endpointid.LoadOrCreate(opts.DataDir)
	if err != nil {
		return err
	}

	wsCfg := cfg.Server.Transports.WS
	mockEffective := cfg.MockAgent.Enabled && !opts.NoMock
	if mockEffective {
		if !wsCfg.Enabled {
			return errors.New("mock_agent.enabled requires server.transports.ws.enabled")
		}
		if err := endpointid.Validate(cfg.MockAgent.EndpointID); err != nil {
			return fmt.Errorf("invalid mock_agent.endpoint_id: %w", err)
		}
	}

	logWriter := &lumberjack.Logger{
		Filename:   filepath.Join(opts.DataDir, "logs", "uspdesk.log"),
		MaxSize:    cfg.Log.MaxSizeMB,
		MaxBackups: cfg.Log.MaxBackups,
		MaxAge:     cfg.Log.MaxAgeDays,
		Compress:   cfg.Log.Compress,
	}
	defer func() { _ = logWriter.Close() }()
	logger := slog.New(logging.NewHandler(io.MultiWriter(os.Stdout, logWriter), parseLevel(cfg.Log.Level)))
	slog.SetDefault(logger)

	ctrl := controller.New(endpointID, controller.Options{
		Policy: wsCfg.SingleSessionPolicy,
		Logger: logger,
	})

	// Enabled transports. Each transport owns its own settings and lifecycle.
	transports := make([]api.TransportStatus, 0, 1)
	var wsLn net.Listener
	var wsHTTP *http.Server
	var wsLoopbackURL string
	if wsCfg.Enabled {
		wsLn, err = net.Listen("tcp", wsCfg.Listen)
		if err != nil {
			return fmt.Errorf("listen on ws transport address %s: %w", wsCfg.Listen, err)
		}
		wsHandler := ws.New(ws.Config{
			Path:         wsCfg.Path,
			PingInterval: time.Duration(wsCfg.PingIntervalSeconds) * time.Second,
			PongTimeout:  time.Duration(wsCfg.PongTimeoutSeconds) * time.Second,
		}, ctrl, logger)
		wsHTTP = &http.Server{Handler: wsHandler, ReadHeaderTimeout: 10 * time.Second}
		endpoints, loopback := buildWSEndpoints(wsLn.Addr(), wsCfg.Path)
		wsLoopbackURL = loopback
		transports = append(transports, api.TransportStatus{
			Type:      "ws",
			Enabled:   true,
			Listening: true,
			Listen:    wsLn.Addr().String(),
			Path:      wsCfg.Path,
			Endpoints: endpoints,
		})
	} else {
		transports = append(transports, api.TransportStatus{Type: "ws", Enabled: false})
	}

	// Local UI/API listener.
	uiLn, err := net.Listen("tcp", cfg.Server.UI.Listen)
	if err != nil {
		if wsLn != nil {
			_ = wsLn.Close()
		}
		return fmt.Errorf("listen on ui address %s: %w", cfg.Server.UI.Listen, err)
	}
	uiURL := "http://" + displayHostPort(uiLn.Addr().String()) + "/"
	apiSrv, err := api.New(api.Options{
		Controller:       ctrl,
		WebFS:            web.Dist(),
		DataDir:          opts.DataDir,
		ConfigPath:       config.Path(opts.DataDir),
		IdentityPath:     endpointid.Path(opts.DataDir),
		UIAddr:           uiLn.Addr().String(),
		Version:          opts.Version,
		MockAgentEnabled: mockEffective,
		Transports:       transports,
	})
	if err != nil {
		_ = uiLn.Close()
		if wsLn != nil {
			_ = wsLn.Close()
		}
		return err
	}
	uiHTTP := &http.Server{Handler: apiSrv, ReadHeaderTimeout: 10 * time.Second}

	sigCtx, stopSig := signal.NotifyContext(parent, os.Interrupt)
	defer stopSig()
	ctx, cancel := context.WithCancel(sigCtx)
	defer cancel()

	errCh := make(chan error, 2)
	if wsHTTP != nil {
		go func() {
			if err := wsHTTP.Serve(wsLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- fmt.Errorf("ws transport server failed: %w", err)
			}
		}()
	}
	go func() {
		if err := uiHTTP.Serve(uiLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("ui server failed: %w", err)
		}
	}()

	logger.Info("uspdesk started",
		"version", opts.Version,
		"controller_id", endpointID,
		"ui_addr", uiLn.Addr().String(),
		"mock_agent", mockEffective,
		"data_dir", opts.DataDir,
	)
	for _, t := range transports {
		for _, ep := range t.Endpoints {
			logger.Info("transport endpoint", "type", t.Type, "scope", ep.Scope, "url", ep.URL)
		}
	}
	fmt.Printf("\nuspdesk %s started\n", opts.Version)
	fmt.Printf("  UI: %s\n", uiURL)
	for _, t := range transports {
		if !t.Enabled {
			fmt.Printf("  %s transport: disabled\n", strings.ToUpper(t.Type))
			continue
		}
		fmt.Printf("  %s transport listening on %s (path %s)\n", strings.ToUpper(t.Type), t.Listen, t.Path)
		for _, ep := range t.Endpoints {
			fmt.Printf("    agent endpoint (%s): %s\n", ep.Scope, ep.URL)
		}
	}
	fmt.Printf("  Controller Endpoint ID: %s\n", endpointID)
	fmt.Printf("  Data directory: %s\n\n", opts.DataDir)
	fmt.Println("  Press Ctrl+C to exit.")

	if !opts.NoBrowser {
		if err := openBrowser(uiURL); err != nil {
			logger.Warn("failed to open the browser automatically; open the UI URL manually", "err", err)
		}
	}

	if mockEffective {
		mock := mockagent.New(mockagent.Options{
			URL:          wsLoopbackURL,
			ControllerID: endpointID,
			EndpointID:   cfg.MockAgent.EndpointID,
			Logger:       logger,
		})
		mock.Start(ctx)
	}

	var runErr error
	select {
	case <-ctx.Done():
		logger.Info("shutting down")
	case runErr = <-errCh:
		logger.Error("server error", "err", runErr)
		cancel()
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer shutdownCancel()
	_ = uiHTTP.Shutdown(shutdownCtx)
	if wsHTTP != nil {
		_ = wsHTTP.Shutdown(shutdownCtx)
	}
	_ = uiLn.Close()
	if wsLn != nil {
		_ = wsLn.Close()
	}
	return runErr
}

// buildWSEndpoints derives the agent-facing URLs from the bound listener
// address. It returns the endpoint list (loopback first) and the loopback URL
// used by tests and the built-in mock agent.
func buildWSEndpoints(addr net.Addr, path string) ([]api.TransportEndpoint, string) {
	host, port, err := net.SplitHostPort(addr.String())
	if err != nil {
		return nil, ""
	}
	urlFor := func(h string) string {
		return "ws://" + net.JoinHostPort(h, port) + path
	}
	switch host {
	case "", "0.0.0.0", "::":
		loopback := urlFor("127.0.0.1")
		endpoints := []api.TransportEndpoint{{Scope: "loopback", URL: loopback}}
		if ip := localIP(); ip != "" && ip != "127.0.0.1" {
			endpoints = append(endpoints, api.TransportEndpoint{Scope: "lan", URL: urlFor(ip)})
		}
		return endpoints, loopback
	default:
		parsed := net.ParseIP(host)
		if strings.EqualFold(host, "localhost") || (parsed != nil && parsed.IsLoopback()) {
			u := urlFor(host)
			return []api.TransportEndpoint{{Scope: "loopback", URL: u}}, u
		}
		u := urlFor(host)
		return []api.TransportEndpoint{{Scope: "address", URL: u}}, u
	}
}

func parseLevel(s string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func displayHostPort(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}

func localIP() string {
	conn, err := net.DialTimeout("udp", "8.8.8.8:80", 500*time.Millisecond)
	if err == nil {
		defer func() { _ = conn.Close() }()
		if a, ok := conn.LocalAddr().(*net.UDPAddr); ok && a.IP != nil && !a.IP.IsUnspecified() {
			return a.IP.String()
		}
	}
	addrs, err := net.InterfaceAddrs()
	if err == nil {
		for _, addr := range addrs {
			if ipNet, ok := addr.(*net.IPNet); ok && !ipNet.IP.IsLoopback() && ipNet.IP.To4() != nil {
				return ipNet.IP.String()
			}
		}
	}
	return "127.0.0.1"
}

func openBrowser(target string) error {
	var cmd string
	var args []string
	switch runtime.GOOS {
	case "windows":
		cmd = "rundll32"
		args = []string{"url.dll,FileProtocolHandler", target}
	case "darwin":
		cmd = "open"
		args = []string{target}
	default:
		cmd = "xdg-open"
		args = []string{target}
	}
	c := exec.Command(cmd, args...)
	if err := c.Start(); err != nil {
		return err
	}
	go func() { _ = c.Wait() }()
	return nil
}
