package usp

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"google.golang.org/protobuf/proto"

	"uspdesk/internal/entity"
	"uspdesk/internal/usp/msg"
	"uspdesk/internal/usp/pb"
	"uspdesk/internal/usp/record"
)

type pendingResult struct {
	response *pb.Msg
	err      error
	status   string
}

type pendingCall struct {
	reqID       string
	msgID       string
	connType    entity.ConnType
	deviceID    string
	op          string
	requestJSON string
	createdAt   time.Time
	respCh      chan pendingResult
}

func (p *pendingCall) deliver(r pendingResult) {
	select {
	case p.respCh <- r:
	default:
	}
}

// SendRequest sends one USP Request over no_session_context on the given
// transport and waits for its Response/Error.
// Setup failures are returned as *entity.RequestError; protocol outcomes are
// returned in HistoryEntry with nil error.
func (s *Service) SendRequest(ctx context.Context, connType entity.ConnType, deviceID, opStr string, args json.RawMessage, timeout time.Duration) (*entity.HistoryEntry, error) {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	if timeout > MaxTimeout {
		timeout = MaxTimeout
	}
	if !entity.IsValidConnType(connType) {
		return nil, &entity.RequestError{Status: 400, Message: "unsupported transport: " + string(connType)}
	}
	msgID := s.nextMsgID()
	start := time.Now()

	s.mu.Lock()
	st, ok := s.sessions.GetSession(entity.SessionKey{ConnType: connType, EndpointID: deviceID})
	if !ok {
		if s.otherMTPMapHas(connType, deviceID) {
			s.mu.Unlock()
			return nil, &entity.RequestError{Status: 409, Message: "device is not connected over " + string(connType)}
		}
		s.mu.Unlock()
		return nil, &entity.RequestError{Status: 404, Message: "device not found: " + deviceID}
	}
	if !st.MTPConnStatus || st.ConnID == "" {
		s.mu.Unlock()
		return nil, &entity.RequestError{Status: 409, Message: "device is not connected"}
	}
	if connType.RequiresReplyDestination() && st.ReplyTopic == "" {
		s.mu.Unlock()
		return nil, &entity.RequestError{Status: 409, Message: "device has no " + string(connType) + " reply destination"}
	}
	version := s.outboundVersionLocked(st)
	reqMsg, op, err := msg.BuildRequest(opStr, args, msgID, version)
	if err != nil {
		s.mu.Unlock()
		return nil, &entity.RequestError{Status: 400, Message: err.Error()}
	}
	reqJSON := msg.PrettyJSON(reqMsg)
	payload, err := proto.Marshal(reqMsg)
	if err != nil {
		s.mu.Unlock()
		return nil, &entity.RequestError{Status: 500, Message: "failed to marshal request: " + err.Error()}
	}
	pc := &pendingCall{
		reqID:       "req-" + msgID,
		msgID:       msgID,
		connType:    connType,
		deviceID:    deviceID,
		op:          string(op),
		requestJSON: reqJSON,
		createdAt:   time.Now(),
		respCh:      make(chan pendingResult, 1),
	}
	s.pending[msgID] = pc
	rec := record.NewNoSession(deviceID, s.endpointID, payload)
	rec.Version = version
	outTrace, sendErr := s.sendRecordLocked(connType, st, rec)
	if sendErr != nil {
		delete(s.pending, msgID)
	}
	s.mu.Unlock()
	s.addTrace(outTrace)

	if sendErr != nil {
		e := entity.HistoryEntry{
			ID:          pc.reqID,
			DeviceID:    deviceID,
			Op:          string(op),
			MsgID:       msgID,
			OK:          false,
			Status:      "send_failed",
			ErrorMsg:    "send failed: " + sendErr.Error(),
			RequestJSON: reqJSON,
			DurationMS:  time.Since(start).Milliseconds(),
			CreatedAt:   time.Now(),
		}
		if err := s.history.PublishHistory(e); err != nil {
			s.log.Warn("failed to publish request history", "err", err, "device", deviceID)
		}
		return &e, nil
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	var res pendingResult
	finished := false
	select {
	case res = <-pc.respCh:
		finished = true
	case <-timer.C:
		res = pendingResult{err: fmt.Errorf("request timed out after %s", timeout), status: "timeout"}
	case <-ctx.Done():
		res = pendingResult{err: fmt.Errorf("request canceled: %v", ctx.Err()), status: "canceled"}
	}
	if !finished {
		s.mu.Lock()
		if _, still := s.pending[msgID]; still {
			delete(s.pending, msgID)
			s.mu.Unlock()
		} else {
			s.mu.Unlock()
		}
		// Salvage a response that was completed concurrently before our cleanup.
		select {
		case r := <-pc.respCh:
			res = r
		default:
		}
	}

	e := s.buildEntry(pc, res, time.Since(start))
	if err := s.history.PublishHistory(*e); err != nil {
		s.log.Warn("failed to publish request history", "err", err, "device", deviceID)
	}
	return e, nil
}

func (s *Service) buildEntry(pc *pendingCall, res pendingResult, duration time.Duration) *entity.HistoryEntry {
	e := &entity.HistoryEntry{
		ID:          pc.reqID,
		DeviceID:    pc.deviceID,
		Op:          pc.op,
		MsgID:       pc.msgID,
		RequestJSON: pc.requestJSON,
		DurationMS:  duration.Milliseconds(),
		CreatedAt:   time.Now(),
	}
	if res.response != nil {
		e.ResponseJSON = msg.PrettyJSON(res.response)
		kind, code, errMsg := msg.Classify(res.response)
		switch kind {
		case msg.ResponseOK:
			e.OK = true
			e.Status = "ok"
		case msg.ResponseError:
			e.Status = "error"
			e.ErrorCode = code
			e.ErrorMsg = errMsg
		default:
			e.Status = "error"
			e.ErrorMsg = errMsg
		}
	}
	if res.err != nil {
		e.OK = false
		if res.status != "" {
			e.Status = res.status
		} else {
			e.Status = "error"
		}
		e.ErrorMsg = res.err.Error()
	}
	return e
}
