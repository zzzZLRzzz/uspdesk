package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"uspdesk/internal/config"
	"uspdesk/internal/entity"
	"uspdesk/internal/transport"
	mqtttransport "uspdesk/internal/transport/mqtt"
	"uspdesk/internal/transport/ws"
)

type transportRuntime struct {
	statuses      []entity.TransportStatus
	wsLn          net.Listener
	wsHTTP        *http.Server
	wsLoopbackURL string
	mqttSrv       *mqtttransport.Server
}

func startTransports(cfg config.Config, handler transport.Handler, registry *transport.Registry, logger *slog.Logger) (*transportRuntime, error) {
	wsCfg := cfg.Server.Transports.WS
	mqttCfg := cfg.Server.Transports.MQTT
	rt := &transportRuntime{statuses: make([]entity.TransportStatus, 0, 2)}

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
		registry.Register(entity.ConnTypeWS, wsHandler)
		rt.wsHTTP = &http.Server{Handler: wsHandler, ReadHeaderTimeout: 10 * time.Second}
		endpoints, loopback := buildWSEndpoints(rt.wsLn.Addr(), wsCfg.Path)
		rt.wsLoopbackURL = loopback
		rt.statuses = append(rt.statuses, entity.TransportStatus{
			Type:      entity.ConnTypeWS,
			Enabled:   true,
			Listening: true,
			Listen:    rt.wsLn.Addr().String(),
			Path:      wsCfg.Path,
			Endpoints: endpoints,
		})
	} else {
		rt.statuses = append(rt.statuses, entity.TransportStatus{Type: entity.ConnTypeWS, Enabled: false})
	}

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
		registry.Register(entity.ConnTypeMQTT, mqttSrv)
		rt.statuses = append(rt.statuses, entity.TransportStatus{
			Type:      entity.ConnTypeMQTT,
			Enabled:   true,
			Listening: true,
			Listen:    mqttSrv.Addr(),
			Topic:     mqttSrv.ControllerTopic(),
			Endpoints: buildMQTTEndpoints(mqttSrv.Addr()),
		})
	} else {
		rt.statuses = append(rt.statuses, entity.TransportStatus{Type: entity.ConnTypeMQTT, Enabled: false})
	}
	return rt, nil
}

func (r *transportRuntime) serve(errCh chan<- error) {
	if r.wsHTTP == nil {
		return
	}
	go func() {
		if err := r.wsHTTP.Serve(r.wsLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("ws transport server failed: %w", err)
		}
	}()
}

func (r *transportRuntime) shutdown(ctx context.Context) {
	if r.wsHTTP != nil {
		_ = r.wsHTTP.Shutdown(ctx)
	}
	r.close()
}

// close releases listeners and brokers; safe to call more than once during
// startup rollback and final shutdown.
func (r *transportRuntime) close() {
	if r.wsLn != nil {
		_ = r.wsLn.Close()
	}
	if r.mqttSrv != nil {
		_ = r.mqttSrv.Close()
	}
}
