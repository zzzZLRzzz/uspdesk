package ws

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	"uspdesk/internal/entity"
	"uspdesk/internal/usp/pb"
)

const (
	maxMessageSize = 4 << 20 // 4 MiB, enough for USP Record payloads
	writeWait      = 10 * time.Second
	sendQueueSize  = 128
)

var (
	ErrClosed        = errors.New("ws connection closed")
	ErrSendQueueFull = errors.New("ws send queue full")
)

// Conn is a single Agent WebSocket connection tracked by Server.
type Conn struct {
	id         string
	remoteAddr string
	ws         *websocket.Conn
	srv        *Server
	send       chan []byte
	done       chan struct{}

	terminateOnce sync.Once
	finishOnce    sync.Once
}

func (c *Conn) info() entity.ConnInfo {
	return entity.ConnInfo{
		ID:            c.id,
		Type:          entity.ConnTypeWS,
		Secure:        c.srv.secure,
		RemoteAddr:    c.remoteAddr,
		SessionPolicy: c.srv.sessionPolicy,
	}
}

func (c *Conn) sendBinary(data []byte) error {
	select {
	case <-c.done:
		return ErrClosed
	default:
	}
	select {
	case c.send <- data:
		return nil
	case <-c.done:
		return ErrClosed
	default:
		return ErrSendQueueFull
	}
}

// close requests a graceful WebSocket close handshake for the given generic
// close reason. It never blocks: the handshake can wait up to five seconds
// for an unresponsive peer, so it runs in the background.
func (c *Conn) close(reason entity.CloseReason, detail string) {
	var code websocket.StatusCode
	switch reason {
	case entity.CloseNormal:
		code = websocket.StatusNormalClosure
	case entity.ClosePolicyViolation:
		code = websocket.StatusPolicyViolation
	default:
		code = websocket.StatusInternalError
	}
	c.closeWith(code, detail)
}

func (c *Conn) closeWith(code websocket.StatusCode, reason string) {
	c.terminateOnce.Do(func() {
		close(c.done)
		go func() {
			if err := c.ws.Close(code, reason); err != nil {
				_ = c.ws.CloseNow()
			}
		}()
	})
}

// abort tears the connection down immediately without a close handshake.
func (c *Conn) abort() {
	c.terminateOnce.Do(func() {
		close(c.done)
		_ = c.ws.CloseNow()
	})
}

func (c *Conn) finish(err error) {
	c.terminateOnce.Do(func() {
		close(c.done)
		_ = c.ws.CloseNow()
	})
	c.finishOnce.Do(func() {
		c.srv.removeConn(c.id)
		if c.srv.handler != nil {
			c.srv.handler.OnClose(c.info(), err)
		}
	})
}

func (c *Conn) writePump() {
	for {
		select {
		case payload := <-c.send:
			ctx, cancel := context.WithTimeout(context.Background(), writeWait)
			err := c.ws.Write(ctx, websocket.MessageBinary, payload)
			cancel()
			if err != nil {
				c.srv.log.Debug("websocket write failed", "conn", c.id, "err", err)
				c.closeWith(websocket.StatusGoingAway, "write error")
				return
			}
		case <-c.done:
			return
		}
	}
}

// pingPump sends periodic WebSocket Ping frames and waits for a Pong carrying
// the same payload within the configured pong timeout. The coder/websocket
// read pump transparently answers peer pings with a payload-echoing pong and
// routes received pongs to the waiting Ping call.
func (c *Conn) pingPump() {
	ticker := time.NewTicker(c.srv.pingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-c.done:
			return
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(context.Background(), c.srv.pongWait)
			err := c.ws.Ping(ctx)
			cancel()
			if err == nil {
				continue
			}
			select {
			case <-c.done:
				return
			default:
			}
			c.srv.log.Warn("websocket ping failed, closing connection", "conn", c.id, "err", err)
			c.abort()
			return
		}
	}
}

func (c *Conn) readPump() {
	c.ws.SetReadLimit(maxMessageSize)
	var readErr error
	defer func() { c.finish(readErr) }()
	for {
		mt, data, err := c.ws.Read(context.Background())
		if err != nil {
			readErr = err
			return
		}
		if mt != websocket.MessageBinary {
			c.srv.log.Warn("closing websocket: non-binary frame received", "conn", c.id, "type", mt)
			c.closeWith(websocket.StatusUnsupportedData, "binary frames only")
			return
		}
		if len(data) == 0 {
			c.srv.log.Warn("closing websocket: empty frame", "conn", c.id)
			c.closeWith(websocket.StatusUnsupportedData, "empty record")
			return
		}
		rec := &pb.Record{}
		if err := proto.Unmarshal(data, rec); err != nil {
			c.srv.log.Warn("closing websocket: invalid USP Record", "conn", c.id, "err", err)
			c.closeWith(websocket.StatusUnsupportedData, "invalid USP record")
			return
		}
		if c.srv.handler != nil {
			c.srv.handler.OnRecord(c.info(), rec, data)
		}
	}
}
