package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/natefinch/lumberjack.v2"

	"uspdesk/internal/config"
	"uspdesk/internal/controller/restapi"
	"uspdesk/internal/entity"
	"uspdesk/internal/logging"
	"uspdesk/internal/mockagent"
	"uspdesk/internal/platform"
	"uspdesk/internal/platform/tlsconfig"
	"uspdesk/internal/repo/logfile"
	"uspdesk/internal/repo/memory"
	"uspdesk/internal/repo/persistent/file"
	"uspdesk/internal/transport"
	mqtttransport "uspdesk/internal/transport/mqtt"
	"uspdesk/internal/usecase/settings"
	"uspdesk/internal/usecase/system"
	templatesusecase "uspdesk/internal/usecase/templates"
	"uspdesk/internal/usecase/usp"
	"uspdesk/web"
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

	cfgStore := file.NewConfigStore(opts.DataDir)
	cfg, err := cfgStore.LoadOrCreate()
	if err != nil {
		return err
	}
	mockEffective := cfg.MockAgent.Enabled && !opts.NoMock
	trCfg := cfg.Server.Transports
	if mockEffective && !trCfg.WS.Enabled && !trCfg.WSS.Enabled && !trCfg.MQTT.Enabled && !trCfg.MQTTS.Enabled {
		return errors.New("mock_agent.enabled requires at least one enabled transport (ws, wss, mqtt, mqtts)")
	}
	if err := ensureDefaultTLS(opts.DataDir, cfg); err != nil {
		return fmt.Errorf("prepare default TLS certificate: %w", err)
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

	registry := transport.NewRegistry()
	historyStore := memory.NewHistoryStore()
	defer func() { _ = historyStore.Close() }()
	uspSvc := usp.New(cfg.Controller.EndpointID, usp.Options{
		Logger:     logger,
		Sessions:   memory.NewSessionStore(),
		History:    historyStore,
		Transports: registry,
	})

	tr, err := startTransports(cfg, opts.DataDir, uspSvc, registry, logger)
	if err != nil {
		return err
	}
	defer tr.close()

	uiLn, uiURL, err := listenUI(cfg.Server.UI.Listen)
	if err != nil {
		return err
	}
	settingsSvc := settings.New(cfgStore)
	requestTemplateStore := file.NewRequestTemplateStore(opts.DataDir)
	templatesSvc := templatesusecase.New(requestTemplateStore)
	logSvc := logfile.New(filepath.Join(opts.DataDir, "logs", "uspdesk.log"))
	systemSvc := system.New(system.Options{
		Version:          opts.Version,
		EndpointID:       cfg.Controller.EndpointID,
		UIAddr:           uiLn.Addr().String(),
		MockAgentEnabled: mockEffective,
		DataDir:          opts.DataDir,
		ConfigPath:       cfgStore.Path(),
		Transports:       tr.statuses,
	}, logSvc)
	apiSrv, err := restapi.New(restapi.Options{
		Devices:   uspSvc,
		Settings:  settingsSvc,
		System:    systemSvc,
		Templates: templatesSvc,
		WebFS:     web.Dist(),
	})
	if err != nil {
		_ = uiLn.Close()
		return err
	}
	uiHTTP := &http.Server{Handler: apiSrv, ReadHeaderTimeout: 10 * time.Second}

	sigCtx, stopSig := signal.NotifyContext(parent, os.Interrupt)
	defer stopSig()
	ctx, cancel := context.WithCancel(sigCtx)
	defer cancel()

	errCh := make(chan error, 2)
	tr.serve(errCh)
	go func() {
		if err := uiHTTP.Serve(uiLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("ui server failed: %w", err)
		}
	}()

	startup := startupInfo{
		version:      opts.Version,
		controllerID: cfg.Controller.EndpointID,
		uiURL:        uiURL,
		uiAddr:       uiLn.Addr().String(),
		dataDir:      opts.DataDir,
		mockEnabled:  mockEffective,
		transports:   tr.statuses,
	}
	logStartup(logger, startup)

	if !opts.NoBrowser {
		if err := platform.OpenBrowser(uiURL); err != nil {
			logger.Warn("failed to open the browser automatically; open the UI URL manually", "err", err)
		}
	}

	if mockEffective {
		startMockAgents(ctx, cfg, opts.DataDir, tr, logger)
	}

	runErr := waitForStop(ctx, errCh, logger)
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer shutdownCancel()
	_ = uiHTTP.Shutdown(shutdownCtx)
	tr.shutdown(shutdownCtx)
	_ = uiLn.Close()
	return runErr
}

// ensureDefaultTLS generates a self-signed certificate for the default TLS
// paths so fresh installations can enable WSS and MQTTS without manual setup.
// Custom certificate paths are left untouched and fail in the TLS loader when
// missing.
func ensureDefaultTLS(dataDir string, cfg config.Config) error {
	tr := cfg.Server.Transports
	isDefault := func(t config.TLSConfig) bool {
		return t.CertFile == config.DefaultTLSCertFile && t.KeyFile == config.DefaultTLSKeyFile
	}
	wssDefault := tr.WSS.Enabled && isDefault(tr.WSS.TLS)
	mqttsDefault := tr.MQTTS.Enabled && isDefault(tr.MQTTS.TLS)
	if !wssDefault && !mqttsDefault {
		return nil
	}
	return tlsconfig.EnsureSelfSigned(
		filepath.Join(dataDir, config.DefaultTLSCertFile),
		filepath.Join(dataDir, config.DefaultTLSKeyFile),
	)
}

// mockAgentIDs derives one distinct Endpoint ID per transport from the
// configured base ID so all four mock agents can hold independent sessions.
func mockAgentIDs(base string) (ws, wss, mqtt, mqtts string) {
	wss = nextMockEndpointID(base)
	mqtt = nextMockEndpointID(wss)
	mqtts = nextMockEndpointID(mqtt)
	return base, wss, mqtt, mqtts
}

func startMockAgents(ctx context.Context, cfg config.Config, dataDir string, tr *transportRuntime, logger *slog.Logger) {
	wsMockID, wssMockID, mqttMockID, mqttsMockID := mockAgentIDs(cfg.MockAgent.EndpointID)

	if tr.wsLoopbackURL != "" {
		mockagent.New(mockagent.Options{
			URL:          tr.wsLoopbackURL,
			ControllerID: cfg.Controller.EndpointID,
			EndpointID:   wsMockID,
			Logger:       logger,
		}).Start(ctx)
	}

	if tr.wssLoopbackURL != "" {
		clientTLS, err := tlsconfig.Client(resolveTLS(dataDir, cfg.Server.Transports.WSS.TLS))
		if err != nil {
			logger.Warn("failed to build wss mock agent TLS config; skipping wss mock agent", "err", err)
		} else {
			mockagent.New(mockagent.Options{
				URL:          tr.wssLoopbackURL,
				ControllerID: cfg.Controller.EndpointID,
				EndpointID:   wssMockID,
				Logger:       logger,
				TLSConfig:    clientTLS,
			}).Start(ctx)
		}
	}

	if tr.mqttSrv != nil {
		mockagent.NewMQTT(mockagent.MQTTConfig{
			BrokerURL:       tr.mqttSrv.BrokerURL(),
			ClientID:        mqttMockID,
			ControllerTopic: tr.mqttSrv.ControllerTopic(),
			AgentTopic:      mqtttransport.AgentTopic(mqttMockID),
			ControllerID:    cfg.Controller.EndpointID,
			EndpointID:      mqttMockID,
			Logger:          logger,
			KeepAlive:       uint16(cfg.Server.Transports.MQTT.KeepAliveSeconds),
		}).Start(ctx)
	}

	if tr.mqttsSrv != nil {
		clientTLS, err := tlsconfig.Client(resolveTLS(dataDir, cfg.Server.Transports.MQTTS.TLS))
		if err != nil {
			logger.Warn("failed to build mqtts mock agent TLS config; skipping mqtts mock agent", "err", err)
		} else {
			mockagent.NewMQTT(mockagent.MQTTConfig{
				BrokerURL:       tr.mqttsSrv.BrokerURL(),
				ClientID:        mqttsMockID,
				ControllerTopic: tr.mqttsSrv.ControllerTopic(),
				AgentTopic:      mqtttransport.AgentTopic(mqttsMockID),
				ControllerID:    cfg.Controller.EndpointID,
				EndpointID:      mqttsMockID,
				Logger:          logger,
				KeepAlive:       uint16(cfg.Server.Transports.MQTTS.KeepAliveSeconds),
				TLSConfig:       clientTLS,
			}).Start(ctx)
		}
	}
}

func transportScheme(t entity.TransportStatus) string {
	if t.Secure {
		if t.Type == entity.ConnTypeMQTT {
			return "mqtts"
		}
		return "wss"
	}
	return string(t.Type)
}

type startupInfo struct {
	version      string
	controllerID string
	uiURL        string
	uiAddr       string
	dataDir      string
	mockEnabled  bool
	transports   []entity.TransportStatus
}

func logStartup(logger *slog.Logger, info startupInfo) {
	logger.Info(fmt.Sprintf("uspdesk started, version=%s, controller_id=%s, ui_addr=%s, mock_agent=%t, data_dir=%s",
		info.version, info.controllerID, info.uiAddr, info.mockEnabled, info.dataDir))
	for _, t := range info.transports {
		for _, ep := range t.Endpoints {
			logger.Info(fmt.Sprintf("%s transport endpoint, %s: %s", transportScheme(t), ep.Scope, ep.URL))
		}
	}
	fmt.Printf("\nuspdesk %s started\n", info.version)
	fmt.Printf("  UI: %s\n", info.uiURL)
	for _, t := range info.transports {
		label := strings.ToUpper(transportScheme(t))
		if !t.Enabled {
			fmt.Printf("  %s transport: disabled\n", label)
			continue
		}
		if t.Type == entity.ConnTypeMQTT {
			fmt.Printf("  %s transport broker listening on %s (controller topic %s)\n", label, t.Listen, t.Topic)
			for _, ep := range t.Endpoints {
				fmt.Printf("    broker endpoint (%s): %s\n", ep.Scope, ep.URL)
			}
			continue
		}
		fmt.Printf("  %s transport listening on %s (path %s)\n", label, t.Listen, t.Path)
		for _, ep := range t.Endpoints {
			fmt.Printf("    agent endpoint (%s): %s\n", ep.Scope, ep.URL)
		}
	}
	fmt.Printf("  Controller Endpoint ID: %s\n", info.controllerID)
	fmt.Printf("  Data directory: %s\n\n", info.dataDir)
	fmt.Println("  Press Ctrl+C to exit.")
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
