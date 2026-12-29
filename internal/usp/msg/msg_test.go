package msg

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"uspdesk/internal/usp/pb"
	"uspdesk/internal/usp/record"
)

func TestMsgTypeLabel(t *testing.T) {
	cases := []struct {
		in   pb.Header_MsgType
		want string
	}{
		{pb.Header_ERROR, "Error"},
		{pb.Header_GET, "GetReq"},
		{pb.Header_GET_RESP, "GetResp"},
		{pb.Header_NOTIFY, "Notify"},
		{pb.Header_NOTIFY_RESP, "NotifyResp"},
		{pb.Header_SET, "SetReq"},
		{pb.Header_SET_RESP, "SetResp"},
		{pb.Header_OPERATE, "OperateReq"},
		{pb.Header_OPERATE_RESP, "OperateResp"},
		{pb.Header_ADD, "AddReq"},
		{pb.Header_ADD_RESP, "AddResp"},
		{pb.Header_DELETE, "DeleteReq"},
		{pb.Header_DELETE_RESP, "DeleteResp"},
		{pb.Header_GET_SUPPORTED_DM, "GetSupportedDMReq"},
		{pb.Header_GET_SUPPORTED_DM_RESP, "GetSupportedDMResp"},
		{pb.Header_GET_INSTANCES, "GetInstancesReq"},
		{pb.Header_GET_INSTANCES_RESP, "GetInstancesResp"},
		{pb.Header_GET_SUPPORTED_PROTO, "GetSupportedProtocolReq"},
		{pb.Header_GET_SUPPORTED_PROTO_RESP, "GetSupportedProtocolResp"},
		{pb.Header_REGISTER, "Register"},
		{pb.Header_REGISTER_RESP, "RegisterResp"},
		{pb.Header_DEREGISTER, "Deregister"},
		{pb.Header_DEREGISTER_RESP, "DeregisterResp"},
		{pb.Header_MsgType(99), ""},
	}
	for _, tc := range cases {
		if got := MsgTypeLabel(tc.in); got != tc.want {
			t.Errorf("MsgTypeLabel(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestRecordMessageType(t *testing.T) {
	m := &pb.Msg{Header: &pb.Header{MsgId: "1", MsgType: pb.Header_GET_RESP}}
	payload, err := proto.Marshal(m)
	if err != nil {
		t.Fatalf("marshal msgs: %v", err)
	}
	if got := RecordMessageType(record.NewNoSession("to", "from", payload)); got != "GetResp" {
		t.Errorf("RecordMessageType(GetResp) = %q", got)
	}
	if got := RecordMessageType(record.NewWebSocketConnect("to", "from")); got != "" {
		t.Errorf("RecordMessageType(connect) = %q, want empty", got)
	}
	if got := RecordMessageType(record.NewNoSession("to", "from", []byte{1, 2, 3})); got != "" {
		t.Errorf("RecordMessageType(invalid) = %q, want empty", got)
	}
	if got := RecordMessageType(nil); got != "" {
		t.Errorf("RecordMessageType(nil) = %q, want empty", got)
	}
}
