package mockagent

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"net/url"
	"sync/atomic"
	"time"

	"github.com/eclipse/paho.golang/autopaho"
	"github.com/eclipse/paho.golang/paho"
	"google.golang.org/protobuf/proto"

	"uspdesk/internal/usp/pb"
	"uspdesk/internal/usp/record"
)

const mqttContentType = "usp.msg"

// MQTTConfig configures the MQTT 5 flavour of the built-in mock Agent.
type MQTTConfig struct {
	BrokerURL       string
	ClientID        string
	ControllerTopic string
	AgentTopic      string
	ControllerID    string
	EndpointID      string
	Logger          *slog.Logger
	ReconnectDelay  time.Duration
	KeepAlive       uint16
	TLSConfig       *tls.Config
}

// MQTTAgent is an independent mock USP Agent that talks MQTT 5 to the
// embedded broker using the controller's Agent and Controller topics.
type MQTTAgent struct {
	opts  MQTTConfig
	model *Model
	cm    atomic.Pointer[autopaho.ConnectionManager]
}

func NewMQTT(opts MQTTConfig) *MQTTAgent {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.ReconnectDelay <= 0 {
		opts.ReconnectDelay = 1 * time.Second
	}
	return &MQTTAgent{opts: opts, model: newModel()}
}

// Start launches the MQTT connection loop in the background.
func (a *MQTTAgent) Start(ctx context.Context) {
	go a.run(ctx)
}

func (a *MQTTAgent) run(ctx context.Context) {
	brokerURL, err := url.Parse(a.opts.BrokerURL)
	if err != nil {
		a.opts.Logger.Error("mock agent mqtt url invalid", "url", a.opts.BrokerURL, "err", err)
		return
	}
	keepAlive := a.opts.KeepAlive
	if keepAlive == 0 {
		keepAlive = 30
	}
	cfg := autopaho.ClientConfig{
		ServerUrls:                    []*url.URL{brokerURL},
		KeepAlive:                     keepAlive,
		CleanStartOnInitialConnection: true,
		SessionExpiryInterval:         0,
		ConnectTimeout:                5 * time.Second,
		ReconnectBackoff:              autopaho.NewConstantBackoff(a.opts.ReconnectDelay),
		TlsCfg:                        a.opts.TLSConfig,
		OnConnectionUp: func(cm *autopaho.ConnectionManager, _ *paho.Connack) {
			go a.onConnected(ctx, cm)
		},
		OnConnectError: func(err error) {
			a.opts.Logger.Warn("mock agent mqtt connect error, retrying", "endpoint", a.opts.EndpointID, "url", a.opts.BrokerURL, "err", err)
		},
		ClientConfig: paho.ClientConfig{
			ClientID: a.opts.ClientID,
			OnPublishReceived: []func(paho.PublishReceived) (bool, error){
				func(pr paho.PublishReceived) (bool, error) {
					if pr.Packet == nil || pr.Packet.Topic != a.opts.AgentTopic {
						return false, nil
					}
					payload := append([]byte(nil), pr.Packet.Payload...)
					if cm := a.cm.Load(); cm != nil {
						go a.handleMessage(ctx, cm, payload)
					}
					return true, nil
				},
			},
		},
	}
	cm, err := autopaho.NewConnection(ctx, cfg)
	if err != nil {
		a.opts.Logger.Error("mock agent mqtt connect failed", "url", a.opts.BrokerURL, "err", err)
		return
	}
	<-ctx.Done()
	disconnectCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	_ = cm.Disconnect(disconnectCtx)
	cancel()
}

func (a *MQTTAgent) onConnected(ctx context.Context, cm *autopaho.ConnectionManager) {
	a.cm.Store(cm)
	subCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	_, err := cm.Subscribe(subCtx, &paho.Subscribe{
		Subscriptions: []paho.SubscribeOptions{{Topic: a.opts.AgentTopic, QoS: 0}},
	})
	cancel()
	if err != nil {
		a.opts.Logger.Warn("mock agent mqtt subscribe failed", "topic", a.opts.AgentTopic, "err", err)
		return
	}
	if err := a.publish(ctx, cm, record.NewMQTTConnect(a.opts.ControllerID, a.opts.EndpointID, a.opts.AgentTopic)); err != nil {
		a.opts.Logger.Warn("mock agent mqtt connect record failed", "err", err)
		return
	}
	a.opts.Logger.Info(fmt.Sprintf("mock agent %s connected, broker=%s, topic=%s", a.opts.EndpointID, a.opts.BrokerURL, a.opts.AgentTopic))
}

func (a *MQTTAgent) handleMessage(ctx context.Context, cm *autopaho.ConnectionManager, payload []byte) {
	rec := &pb.Record{}
	if err := proto.Unmarshal(payload, rec); err != nil {
		return
	}
	if rec.ToId != a.opts.EndpointID || rec.FromId != a.opts.ControllerID {
		return
	}
	switch rt := rec.RecordType.(type) {
	case *pb.Record_NoSessionContext:
		body := rt.NoSessionContext.GetPayload()
		if len(body) == 0 {
			return
		}
		req := &pb.Msg{}
		if err := proto.Unmarshal(body, req); err != nil || req.Body == nil {
			return
		}
		if _, ok := req.Body.MsgBody.(*pb.Body_Request); !ok {
			return
		}
		respMsg := a.model.HandleRequest(req)
		if respMsg == nil {
			return
		}
		respPayload, err := proto.Marshal(respMsg)
		if err != nil {
			return
		}
		respRec := record.NewNoSession(a.opts.ControllerID, a.opts.EndpointID, respPayload)
		if err := a.publish(ctx, cm, respRec); err != nil {
			a.opts.Logger.Warn("mock agent mqtt send response failed", "err", err)
		}
	case *pb.Record_Disconnect:
		_ = a.publish(ctx, cm, record.NewMQTTConnect(a.opts.ControllerID, a.opts.EndpointID, a.opts.AgentTopic))
	default:
		// session_context and other record types are ignored for now.
	}
}

func (a *MQTTAgent) publish(ctx context.Context, cm *autopaho.ConnectionManager, rec *pb.Record) error {
	data, err := proto.Marshal(rec)
	if err != nil {
		return err
	}
	pubCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if _, err := cm.Publish(pubCtx, &paho.Publish{
		QoS:        0,
		Topic:      a.opts.ControllerTopic,
		Payload:    data,
		Properties: &paho.PublishProperties{ContentType: mqttContentType},
	}); err != nil {
		return fmt.Errorf("publish record: %w", err)
	}
	return nil
}
