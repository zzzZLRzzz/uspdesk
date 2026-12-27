package mockagent

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	"uspdesk/internal/usp/pb"
	"uspdesk/internal/usp/record"
)

const agentSubprotocol = "v1.usp"

// dialHTTPClient disables environment proxies: the mock agent always talks to
// the local uspdesk listener and must not be routed through an HTTP proxy.
var dialHTTPClient = &http.Client{Transport: &http.Transport{Proxy: nil}}

type Options struct {
	URL            string
	ControllerID   string
	EndpointID     string
	Logger         *slog.Logger
	ReconnectDelay time.Duration
	TLSConfig      *tls.Config
}

// Agent is an independent mock USP Agent that connects over a real WebSocket.
// It deliberately does not share session/connection code with the controller.
type Agent struct {
	opts  Options
	model *Model
}

func New(opts Options) *Agent {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.ReconnectDelay <= 0 {
		opts.ReconnectDelay = 1 * time.Second
	}
	return &Agent{opts: opts, model: newModel()}
}

// Start launches the connect/reconnect loop in the background.
func (a *Agent) Start(ctx context.Context) {
	go a.loop(ctx)
}

func (a *Agent) loop(ctx context.Context) {
	var lastErr string
	for {
		if ctx.Err() != nil {
			return
		}
		err := a.runOnce(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			if err.Error() != lastErr {
				a.opts.Logger.Warn("mock agent connection ended, retrying", "endpoint", a.opts.EndpointID, "url", a.opts.URL, "err", err)
				lastErr = err.Error()
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(a.opts.ReconnectDelay):
		}
	}
}

func (a *Agent) runOnce(ctx context.Context) error {
	dialCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	httpClient := dialHTTPClient
	if a.opts.TLSConfig != nil {
		httpClient = &http.Client{Transport: &http.Transport{Proxy: nil, TLSClientConfig: a.opts.TLSConfig}}
	}
	conn, resp, err := websocket.Dial(dialCtx, a.opts.URL, &websocket.DialOptions{
		Subprotocols: []string{agentSubprotocol},
		HTTPClient:   httpClient,
	})
	cancel()
	if err != nil {
		if resp != nil {
			return fmt.Errorf("dial failed: %w (http %d)", err, resp.StatusCode)
		}
		return fmt.Errorf("dial failed: %w", err)
	}
	defer func() { _ = conn.CloseNow() }()
	stop := context.AfterFunc(ctx, func() { _ = conn.CloseNow() })
	defer stop()

	if conn.Subprotocol() != agentSubprotocol {
		return errors.New("server did not negotiate Sec-WebSocket-Protocol v1.usp")
	}

	if err := a.writeRecord(ctx, conn, record.NewWebSocketConnect(a.opts.ControllerID, a.opts.EndpointID)); err != nil {
		return fmt.Errorf("send connect record: %w", err)
	}
	a.opts.Logger.Info(fmt.Sprintf("mock agent %s connected, url=%s", a.opts.EndpointID, a.opts.URL))

	for {
		mt, data, err := conn.Read(ctx)
		if err != nil {
			return err
		}
		if mt != websocket.MessageBinary {
			continue
		}
		rec := &pb.Record{}
		if err := proto.Unmarshal(data, rec); err != nil {
			continue
		}
		if rec.ToId != a.opts.EndpointID || rec.FromId != a.opts.ControllerID {
			continue
		}
		switch rt := rec.RecordType.(type) {
		case *pb.Record_NoSessionContext:
			payload := rt.NoSessionContext.GetPayload()
			if len(payload) == 0 {
				continue
			}
			req := &pb.Msg{}
			if err := proto.Unmarshal(payload, req); err != nil || req.Body == nil {
				continue
			}
			if _, ok := req.Body.MsgBody.(*pb.Body_Request); !ok {
				continue
			}
			respMsg := a.model.HandleRequest(req)
			if respMsg == nil {
				continue
			}
			respPayload, err := proto.Marshal(respMsg)
			if err != nil {
				continue
			}
			respRec := record.NewNoSession(a.opts.ControllerID, a.opts.EndpointID, respPayload)
			if err := a.writeRecord(ctx, conn, respRec); err != nil {
				return fmt.Errorf("send response record: %w", err)
			}
		case *pb.Record_Disconnect:
			// Re-announce the connection so the endpoint stays usable on this WebSocket.
			if err := a.writeRecord(ctx, conn, record.NewWebSocketConnect(a.opts.ControllerID, a.opts.EndpointID)); err != nil {
				return err
			}
		default:
			// session_context and other record types are ignored for now.
		}
	}
}

func (a *Agent) writeRecord(ctx context.Context, conn *websocket.Conn, rec *pb.Record) error {
	data, err := proto.Marshal(rec)
	if err != nil {
		return err
	}
	writeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return conn.Write(writeCtx, websocket.MessageBinary, data)
}
