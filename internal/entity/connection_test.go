package entity

import "testing"

func TestAllConnTypesAndValidation(t *testing.T) {
	all := AllConnTypes()
	if len(all) != 2 || all[0] != ConnTypeWS || all[1] != ConnTypeMQTT {
		t.Fatalf("AllConnTypes = %v, want [ws mqtt]", all)
	}
	for _, ct := range all {
		if !IsValidConnType(ct) {
			t.Errorf("IsValidConnType(%q) = false, want true", ct)
		}
	}
	for _, bad := range []ConnType{"", "stomp", "ws "} {
		if IsValidConnType(bad) {
			t.Errorf("IsValidConnType(%q) = true, want false", bad)
		}
	}
}

func TestSessionSendTarget(t *testing.T) {
	st := Session{ConnID: "conn-1", ReplyTopic: "usp/self::dev/endpoint"}
	if got := st.SendTarget(ConnTypeWS); got != "conn-1" {
		t.Errorf("ws SendTarget = %q, want conn-1", got)
	}
	if got := st.SendTarget(ConnTypeMQTT); got != "usp/self::dev/endpoint" {
		t.Errorf("mqtt SendTarget = %q, want reply topic", got)
	}
	if !ConnTypeMQTT.RequiresReplyDestination() || ConnTypeWS.RequiresReplyDestination() {
		t.Errorf("RequiresReplyDestination mismatch: ws=%v mqtt=%v", ConnTypeWS.RequiresReplyDestination(), ConnTypeMQTT.RequiresReplyDestination())
	}
}
