package app

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"time"

	"uspdesk/internal/config"
	"uspdesk/internal/entity"
	"uspdesk/internal/platform/tlsconfig"
	"uspdesk/internal/transport"
	mqtttransport "uspdesk/internal/transport/mqtt"
	"uspdesk/internal/transport/ws"
)

type transportRuntime struct {
	statuses       []entity.TransportStatus
	wsLn           net.Listener
	wsHTTP         *http.Server
	wsLoopbackURL  string
	wssLn          net.Listener
	wssHTTP        *http.Server
	wssLoopbackURL string
	mqttSrv        *mqtttransport.Server
	mqttsSrv       *mqtttransport.Server
}

func resolveTLS(dataDir string, cfg config.TLSConfig) tlsconfig.Options {
	resolve := func(p string) string {
		if p == "" || filepath.IsAbs(p) {
			return p
		}
		return filepath.Join(dataDir, p)
	}
	return tlsconfig.Options{
		CertFile:          resolve(cfg.CertFile),
		KeyFile:           resolve(cfg.KeyFile),
		ClientCAFile:      resolve(cfg.ClientCAFile),
		RequireClientCert: cfg.RequireClientCert,
		MinVersion:        cfg.MinVersion,
	}
}

func startTransports(cfg config.Config, dataDir string, handler transport.Handler, registry *transport.Registry, logger *slog.Logger) (*transportRuntime, error) {
	wsCfg := cfg.Server.Transports.WS
	wssCfg := cfg.Server.Transports.WSS
	mqttCfg := cfg.Server.Transports.MQTT
	mqttsCfg := cfg.Server.Transports.MQTTS
	rt := &transportRuntime{statuses: make([]entity.TransportStatus, 0, 4)}

	// WS (plain)
	if wsCfg.Enabled {
		ln, err := net.Listen("tcp", wsCfg.Listen)
		if err != nil {
			return nil, fmt.Errorf("listen on ws transport address %s: %w", wsCfg.Listen, err)
		}
		rt.wsLn = ln
		wsHandler := ws.New(ws.Config{
			Path:          wsCfg.Path,
			PingInterval:  time.Duration(wsCfg.PingIntervalSeconds) * time.Second,
			PongTimeout:   time.Duration(wsCfg.PongTimeoutSeconds) * time.Second,
			SessionPolicy: wsCfg.SingleSessionPolicy,
		}, handler, logger)
		registry.Register(entity.TransportID{Type: entity.ConnTypeWS}, wsHandler)
		rt.wsHTTP = &http.Server{Handler: wsHandler, ReadHeaderTimeout: 10 * time.Second}
		endpoints, loopback := buildWSEndpoints(rt.wsLn.Addr(), wsCfg.Path, "ws")
		rt.wsLoopbackURL = loopback
		rt.statuses = append(rt.statuses, entity.TransportStatus{
			Type:      entity.ConnTypeWS,
			Secure:    false,
			Enabled:   true,
			Listening: true,
			Listen:    rt.wsLn.Addr().String(),
			Path:      wsCfg.Path,
			Endpoints: endpoints,
		})
	} else {
		rt.statuses = append(rt.statuses, entity.TransportStatus{Type: entity.ConnTypeWS, Secure: false, Enabled: false})
	}

	// WSS (WebSocket over TLS, same WS handler with a dedicated server)
	if wssCfg.Enabled {
		tlsOpts := resolveTLS(dataDir, wssCfg.TLS)
		tlsCfg, err := tlsconfig.Server(tlsOpts)
		if err != nil {
			rt.close()
			return nil, fmt.Errorf("wss transport: %w", err)
		}
		ln, err := net.Listen("tcp", wssCfg.Listen)
		if err != nil {
			rt.close()
			return nil, fmt.Errorf("listen on wss transport address %s: %w", wssCfg.Listen, err)
		}
		rt.wssLn = tls.NewListener(ln, tlsCfg)
		wssHandler := ws.New(ws.Config{
			Path:          wssCfg.Path,
			PingInterval:  time.Duration(wssCfg.PingIntervalSeconds) * time.Second,
			PongTimeout:   time.Duration(wssCfg.PongTimeoutSeconds) * time.Second,
			SessionPolicy: wssCfg.SingleSessionPolicy,
			Secure:        true,
		}, handler, logger)
		registry.Register(entity.TransportID{Type: entity.ConnTypeWS, Secure: true}, wssHandler)
		rt.wssHTTP = &http.Server{Handler: wssHandler, ReadHeaderTimeout: 10 * time.Second}
		endpoints, loopback := buildWSEndpoints(rt.wssLn.Addr(), wssCfg.Path, "wss")
		rt.wssLoopbackURL = loopback
		rt.statuses = append(rt.statuses, entity.TransportStatus{
			Type:      entity.ConnTypeWS,
			Secure:    true,
			Enabled:   true,
			Listening: true,
			Listen:    rt.wssLn.Addr().String(),
			Path:      wssCfg.Path,
			Endpoints: endpoints,
		})
	} else {
		rt.statuses = append(rt.statuses, entity.TransportStatus{Type: entity.ConnTypeWS, Secure: true, Enabled: false})
	}

	// MQTT (plain)
	if mqttCfg.Enabled {
		mqttSrv, err := mqtttransport.New(mqtttransport.Config{
			Listen:    mqttCfg.Listen,
			KeepAlive: time.Duration(mqttCfg.KeepAliveSeconds) * time.Second,
		}, handler, logger)
		if err != nil {
			rt.close()
			return nil, err
		}
		rt.mqttSrv = mqttSrv
		registry.Register(entity.TransportID{Type: entity.ConnTypeMQTT}, mqttSrv)
		rt.statuses = append(rt.statuses, entity.TransportStatus{
			Type:      entity.ConnTypeMQTT,
			Secure:    false,
			Enabled:   true,
			Listening: true,
			Listen:    mqttSrv.Addr(),
			Topic:     mqttSrv.ControllerTopic(),
			Endpoints: buildMQTTEndpoints(mqttSrv.Addr(), "mqtt"),
		})
	} else {
		rt.statuses = append(rt.statuses, entity.TransportStatus{Type: entity.ConnTypeMQTT, Secure: false, Enabled: false})
	}

	// MQTTS (MQTT over TLS)
	if mqttsCfg.Enabled {
		tlsOpts := resolveTLS(dataDir, mqttsCfg.TLS)
		serverTLS, err := tlsconfig.Server(tlsOpts)
		if err != nil {
			rt.close()
			return nil, fmt.Errorf("mqtts transport: %w", err)
		}
		clientTLS, err := tlsconfig.Client(tlsOpts)
		if err != nil {
			rt.close()
			return nil, fmt.Errorf("mqtts transport client: %w", err)
		}
		mqttsSrv, err := mqtttransport.New(mqtttransport.Config{
			Listen:    mqttsCfg.Listen,
			KeepAlive: time.Duration(mqttsCfg.KeepAliveSeconds) * time.Second,
			TLS:       serverTLS,
			ClientTLS: clientTLS,
		}, handler, logger)
		if err != nil {
			rt.close()
			return nil, err
		}
		rt.mqttsSrv = mqttsSrv
		registry.Register(entity.TransportID{Type: entity.ConnTypeMQTT, Secure: true}, mqttsSrv)
		rt.statuses = append(rt.statuses, entity.TransportStatus{
			Type:      entity.ConnTypeMQTT,
			Secure:    true,
			Enabled:   true,
			Listening: true,
			Listen:    mqttsSrv.Addr(),
			Topic:     mqttsSrv.ControllerTopic(),
			Endpoints: buildMQTTEndpoints(mqttsSrv.Addr(), "mqtts"),
		})
	} else {
		rt.statuses = append(rt.statuses, entity.TransportStatus{Type: entity.ConnTypeMQTT, Secure: true, Enabled: false})
	}
	return rt, nil
}

func (r *transportRuntime) serve(errCh chan<- error) {
	if r.wsHTTP != nil {
		go func() {
			if err := r.wsHTTP.Serve(r.wsLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- fmt.Errorf("ws transport server failed: %w", err)
			}
		}()
	}
	if r.wssHTTP != nil {
		go func() {
			if err := r.wssHTTP.Serve(r.wssLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- fmt.Errorf("wss transport server failed: %w", err)
			}
		}()
	}
}

func (r *transportRuntime) shutdown(ctx context.Context) {
	if r.wsHTTP != nil {
		_ = r.wsHTTP.Shutdown(ctx)
	}
	if r.wssHTTP != nil {
		_ = r.wssHTTP.Shutdown(ctx)
	}
	r.close()
}

// close releases listeners and brokers; safe to call more than once during
// startup rollback and final shutdown.
func (r *transportRuntime) close() {
	if r.wsLn != nil {
		_ = r.wsLn.Close()
	}
	if r.wssLn != nil {
		_ = r.wssLn.Close()
	}
	if r.mqttSrv != nil {
		_ = r.mqttSrv.Close()
	}
	if r.mqttsSrv != nil {
		_ = r.mqttsSrv.Close()
	}
}
