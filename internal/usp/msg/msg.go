package msg

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"uspdesk/internal/usp/path"
	"uspdesk/internal/usp/pb"
	"uspdesk/internal/usp/record"
)

type Op string

const (
	OpGet                  Op = "get"
	OpGetSupportedDM       Op = "get_supported_dm"
	OpGetInstances         Op = "get_instances"
	OpGetSupportedProtocol Op = "get_supported_protocol"
	OpSet                  Op = "set"
	OpAdd                  Op = "add"
	OpDelete               Op = "delete"
	OpOperate              Op = "operate"
)

var opMsgTypes = map[Op]pb.Header_MsgType{
	OpGet:                  pb.Header_GET,
	OpGetSupportedDM:       pb.Header_GET_SUPPORTED_DM,
	OpGetInstances:         pb.Header_GET_INSTANCES,
	OpGetSupportedProtocol: pb.Header_GET_SUPPORTED_PROTO,
	OpSet:                  pb.Header_SET,
	OpAdd:                  pb.Header_ADD,
	OpDelete:               pb.Header_DELETE,
	OpOperate:              pb.Header_OPERATE,
}

func ParseOp(s string) (Op, error) {
	op := Op(s)
	if _, ok := opMsgTypes[op]; !ok {
		return "", fmt.Errorf("unsupported operation %q", s)
	}
	return op, nil
}

func (o Op) MsgType() pb.Header_MsgType {
	return opMsgTypes[o]
}

type ParamSetting struct {
	Param    string `json:"param"`
	Value    string `json:"value"`
	Required bool   `json:"required"`
}

type ObjectParams struct {
	ObjPath       string         `json:"obj_path"`
	ParamSettings []ParamSetting `json:"param_settings"`
}

type GetArgs struct {
	ParamPaths []string `json:"param_paths"`
	MaxDepth   uint32   `json:"max_depth"`
}

type GetSupportedDMArgs struct {
	ObjPaths            []string `json:"obj_paths"`
	FirstLevelOnly      bool     `json:"first_level_only"`
	ReturnCommands      bool     `json:"return_commands"`
	ReturnEvents        bool     `json:"return_events"`
	ReturnParams        bool     `json:"return_params"`
	ReturnUniqueKeySets bool     `json:"return_unique_key_sets"`
}

type GetInstancesArgs struct {
	ObjPaths       []string `json:"obj_paths"`
	FirstLevelOnly bool     `json:"first_level_only"`
}

type SetArgs struct {
	AllowPartial bool           `json:"allow_partial"`
	UpdateObjs   []ObjectParams `json:"update_objs"`
}

type AddArgs struct {
	AllowPartial bool           `json:"allow_partial"`
	CreateObjs   []ObjectParams `json:"create_objs"`
}

type DeleteArgs struct {
	AllowPartial bool     `json:"allow_partial"`
	ObjPaths     []string `json:"obj_paths"`
}

type OperateArgs struct {
	Command    string            `json:"command"`
	CommandKey string            `json:"command_key"`
	SendResp   bool              `json:"send_resp"`
	InputArgs  map[string]string `json:"input_args"`
}

func decodeArgs(raw json.RawMessage, out any) error {
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("parse args: %w", err)
	}
	return nil
}

// BuildRequest builds a usp.Msg Request for the given operation and JSON args.
// uspVersion is the declared USP version of the target device; fields introduced
// after that version are rejected instead of relying on the Agent ignoring them.
func BuildRequest(opStr string, args json.RawMessage, msgID, uspVersion string) (*pb.Msg, Op, error) {
	version, _ := record.OutboundVersion(uspVersion)
	op, err := ParseOp(opStr)
	if err != nil {
		return nil, "", err
	}
	req := &pb.Request{}
	switch op {
	case OpGet:
		var a GetArgs
		if err := decodeArgs(args, &a); err != nil {
			return nil, "", err
		}
		if len(a.ParamPaths) == 0 {
			return nil, "", errors.New("param_paths must not be empty")
		}
		for _, p := range a.ParamPaths {
			if err := path.Validate(p); err != nil {
				return nil, "", fmt.Errorf("invalid param_paths %q: %w", p, err)
			}
		}
		if a.MaxDepth != 0 && !record.VersionAtLeast(version, 1, 2) {
			return nil, "", fmt.Errorf("max_depth requires USP 1.2 or newer (device uses %s)", version)
		}
		req.ReqType = &pb.Request_Get{Get: &pb.Get{ParamPaths: a.ParamPaths, MaxDepth: a.MaxDepth}}
	case OpGetSupportedDM:
		var a GetSupportedDMArgs
		if err := decodeArgs(args, &a); err != nil {
			return nil, "", err
		}
		if len(a.ObjPaths) == 0 {
			return nil, "", errors.New("obj_paths must not be empty")
		}
		for _, p := range a.ObjPaths {
			if err := path.ValidateObjectPath(p); err != nil {
				return nil, "", fmt.Errorf("invalid obj_paths %q: %w", p, err)
			}
		}
		if a.ReturnUniqueKeySets && !record.VersionAtLeast(version, 1, 2) {
			return nil, "", fmt.Errorf("return_unique_key_sets requires USP 1.2 or newer (device uses %s)", version)
		}
		req.ReqType = &pb.Request_GetSupportedDm{GetSupportedDm: &pb.GetSupportedDM{
			ObjPaths:            a.ObjPaths,
			FirstLevelOnly:      a.FirstLevelOnly,
			ReturnCommands:      a.ReturnCommands,
			ReturnEvents:        a.ReturnEvents,
			ReturnParams:        a.ReturnParams,
			ReturnUniqueKeySets: a.ReturnUniqueKeySets,
		}}
	case OpGetInstances:
		var a GetInstancesArgs
		if err := decodeArgs(args, &a); err != nil {
			return nil, "", err
		}
		if len(a.ObjPaths) == 0 {
			return nil, "", errors.New("obj_paths must not be empty")
		}
		for _, p := range a.ObjPaths {
			if err := path.ValidateObjectPath(p); err != nil {
				return nil, "", fmt.Errorf("invalid obj_paths %q: %w", p, err)
			}
		}
		req.ReqType = &pb.Request_GetInstances{GetInstances: &pb.GetInstances{ObjPaths: a.ObjPaths, FirstLevelOnly: a.FirstLevelOnly}}
	case OpGetSupportedProtocol:
		req.ReqType = &pb.Request_GetSupportedProtocol{GetSupportedProtocol: &pb.GetSupportedProtocol{ControllerSupportedProtocolVersions: record.SupportedVersions}}
	case OpSet:
		var a SetArgs
		if err := decodeArgs(args, &a); err != nil {
			return nil, "", err
		}
		if len(a.UpdateObjs) == 0 {
			return nil, "", errors.New("update_objs must not be empty")
		}
		out := &pb.Set{AllowPartial: a.AllowPartial}
		for i, o := range a.UpdateObjs {
			if err := path.ValidateObjectPath(o.ObjPath); err != nil {
				return nil, "", fmt.Errorf("invalid update_objs[%d].obj_path: %w", i, err)
			}
			if len(o.ParamSettings) == 0 {
				return nil, "", fmt.Errorf("update_objs[%d].param_settings must not be empty", i)
			}
			uo := &pb.Set_UpdateObject{ObjPath: o.ObjPath}
			for j, ps := range o.ParamSettings {
				if err := path.ValidateRelativeParam(ps.Param); err != nil {
					return nil, "", fmt.Errorf("invalid update_objs[%d].param_settings[%d].param: %w", i, j, err)
				}
				uo.ParamSettings = append(uo.ParamSettings, &pb.Set_UpdateParamSetting{Param: ps.Param, Value: ps.Value, Required: ps.Required})
			}
			out.UpdateObjs = append(out.UpdateObjs, uo)
		}
		req.ReqType = &pb.Request_Set{Set: out}
	case OpAdd:
		var a AddArgs
		if err := decodeArgs(args, &a); err != nil {
			return nil, "", err
		}
		if len(a.CreateObjs) == 0 {
			return nil, "", errors.New("create_objs must not be empty")
		}
		out := &pb.Add{AllowPartial: a.AllowPartial}
		for i, o := range a.CreateObjs {
			if err := path.ValidateObjectPath(o.ObjPath); err != nil {
				return nil, "", fmt.Errorf("invalid create_objs[%d].obj_path: %w", i, err)
			}
			co := &pb.Add_CreateObject{ObjPath: o.ObjPath}
			for j, ps := range o.ParamSettings {
				if err := path.ValidateRelativeParam(ps.Param); err != nil {
					return nil, "", fmt.Errorf("invalid create_objs[%d].param_settings[%d].param: %w", i, j, err)
				}
				co.ParamSettings = append(co.ParamSettings, &pb.Add_CreateParamSetting{Param: ps.Param, Value: ps.Value, Required: ps.Required})
			}
			out.CreateObjs = append(out.CreateObjs, co)
		}
		req.ReqType = &pb.Request_Add{Add: out}
	case OpDelete:
		var a DeleteArgs
		if err := decodeArgs(args, &a); err != nil {
			return nil, "", err
		}
		if len(a.ObjPaths) == 0 {
			return nil, "", errors.New("obj_paths must not be empty")
		}
		for i, p := range a.ObjPaths {
			if err := path.ValidateObjectPath(p); err != nil {
				return nil, "", fmt.Errorf("invalid obj_paths[%d]: %w", i, err)
			}
		}
		req.ReqType = &pb.Request_Delete{Delete: &pb.Delete{AllowPartial: a.AllowPartial, ObjPaths: a.ObjPaths}}
	case OpOperate:
		var a OperateArgs
		if err := decodeArgs(args, &a); err != nil {
			return nil, "", err
		}
		if err := path.ValidateCommandPath(a.Command); err != nil {
			return nil, "", fmt.Errorf("invalid command: %w", err)
		}
		req.ReqType = &pb.Request_Operate{Operate: &pb.Operate{Command: a.Command, CommandKey: a.CommandKey, SendResp: a.SendResp, InputArgs: a.InputArgs}}
	}
	m := &pb.Msg{
		Header: &pb.Header{MsgId: msgID, MsgType: op.MsgType()},
		Body:   &pb.Body{MsgBody: &pb.Body_Request{Request: req}},
	}
	return m, op, nil
}

// PrettyJSON renders a protobuf message as indented JSON with proto field names.
func PrettyJSON(m proto.Message) string {
	if m == nil {
		return ""
	}
	raw, err := protojson.MarshalOptions{UseProtoNames: true}.Marshal(m)
	if err != nil {
		return fmt.Sprintf("{\"error\": %q}", "protojson: "+err.Error())
	}
	var out bytes.Buffer
	if err := json.Indent(&out, raw, "", "  "); err != nil {
		return string(raw)
	}
	return out.String()
}

// MsgTypeLabel returns the short display label for a USP message type, such as
// GetReq or GetResp. Unknown values return an empty string.
func MsgTypeLabel(t pb.Header_MsgType) string {
	switch t {
	case pb.Header_ERROR:
		return "Error"
	case pb.Header_GET:
		return "GetReq"
	case pb.Header_GET_RESP:
		return "GetResp"
	case pb.Header_NOTIFY:
		return "Notify"
	case pb.Header_NOTIFY_RESP:
		return "NotifyResp"
	case pb.Header_SET:
		return "SetReq"
	case pb.Header_SET_RESP:
		return "SetResp"
	case pb.Header_OPERATE:
		return "OperateReq"
	case pb.Header_OPERATE_RESP:
		return "OperateResp"
	case pb.Header_ADD:
		return "AddReq"
	case pb.Header_ADD_RESP:
		return "AddResp"
	case pb.Header_DELETE:
		return "DeleteReq"
	case pb.Header_DELETE_RESP:
		return "DeleteResp"
	case pb.Header_GET_SUPPORTED_DM:
		return "GetSupportedDMReq"
	case pb.Header_GET_SUPPORTED_DM_RESP:
		return "GetSupportedDMResp"
	case pb.Header_GET_INSTANCES:
		return "GetInstancesReq"
	case pb.Header_GET_INSTANCES_RESP:
		return "GetInstancesResp"
	case pb.Header_GET_SUPPORTED_PROTO:
		return "GetSupportedProtocolReq"
	case pb.Header_GET_SUPPORTED_PROTO_RESP:
		return "GetSupportedProtocolResp"
	case pb.Header_REGISTER:
		return "Register"
	case pb.Header_REGISTER_RESP:
		return "RegisterResp"
	case pb.Header_DEREGISTER:
		return "Deregister"
	case pb.Header_DEREGISTER_RESP:
		return "DeregisterResp"
	default:
		return ""
	}
}

// RecordMessageType returns the MsgTypeLabel for the usp.Msg carried in a
// no_session_context record payload, or "" when the record carries no
// decodable usp.Msg.
func RecordMessageType(rec *pb.Record) string {
	if rec == nil {
		return ""
	}
	nsc, ok := rec.RecordType.(*pb.Record_NoSessionContext)
	if !ok || len(nsc.NoSessionContext.GetPayload()) == 0 {
		return ""
	}
	m := &pb.Msg{}
	if err := proto.Unmarshal(nsc.NoSessionContext.GetPayload(), m); err != nil || m.Header == nil {
		return ""
	}
	return MsgTypeLabel(m.Header.MsgType)
}

// ResponseKind classifies the body of a usp.Msg.
type ResponseKind int

const (
	ResponseUnknown ResponseKind = iota
	ResponseOK
	ResponseError
)

func Classify(m *pb.Msg) (kind ResponseKind, code uint32, errMsg string) {
	if m == nil || m.Body == nil {
		return ResponseUnknown, 0, "empty message body"
	}
	switch b := m.Body.MsgBody.(type) {
	case *pb.Body_Response:
		if b.Response == nil || b.Response.RespType == nil {
			return ResponseUnknown, 0, "empty response body"
		}
		return ResponseOK, 0, ""
	case *pb.Body_Error:
		if b.Error == nil {
			return ResponseUnknown, 0, "empty error body"
		}
		return ResponseError, b.Error.ErrCode, b.Error.ErrMsg
	default:
		return ResponseUnknown, 0, "unexpected message body"
	}
}
