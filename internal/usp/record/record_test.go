package record

import (
	"testing"

	"uspdesk/internal/usp/pb"
)

func TestValidateEnvelope(t *testing.T) {
	rec := NewWebSocketConnect("uuid::ctl", "self::agent")
	if err := ValidateEnvelope(rec); err != nil {
		t.Fatalf("valid connect record rejected: %v", err)
	}
	cases := []struct {
		name string
		mod  func(*pb.Record)
	}{
		{"missing from_id", func(r *pb.Record) { r.FromId = "" }},
		{"missing to_id", func(r *pb.Record) { r.ToId = "" }},
		{"bad version", func(r *pb.Record) { r.Version = "v1.5" }},
		{"empty version", func(r *pb.Record) { r.Version = "" }},
		{"missing record type", func(r *pb.Record) { r.RecordType = nil }},
		{"unknown payload security", func(r *pb.Record) { r.PayloadSecurity = pb.Record_PayloadSecurity(9) }},
	}
	for _, tc := range cases {
		r := NewWebSocketConnect("uuid::ctl", "self::agent")
		tc.mod(r)
		if err := ValidateEnvelope(r); err == nil {
			t.Errorf("%s: expected error", tc.name)
		}
	}
}

func TestNoSessionRecord(t *testing.T) {
	r := NewNoSession("self::agent", "uuid::ctl", []byte{1, 2, 3})
	if err := ValidateEnvelope(r); err != nil {
		t.Fatal(err)
	}
	ns, ok := r.RecordType.(*pb.Record_NoSessionContext)
	if !ok {
		t.Fatalf("wrong record type %T", r.RecordType)
	}
	if string(ns.NoSessionContext.Payload) != string([]byte{1, 2, 3}) {
		t.Fatalf("payload mismatch")
	}
	if RecordTypeName(r) != "no_session_context" {
		t.Fatalf("type name = %q", RecordTypeName(r))
	}
}
