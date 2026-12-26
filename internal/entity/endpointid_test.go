package entity

import (
	"strings"
	"testing"
)

func TestValidateEndpointID(t *testing.T) {
	valid := []string{
		"uuid::f81d4fae-7dec-11d0-a765-00a0c91e6bf6",
		"self::mock-cpe-001",
		"self::my-controller",
		"self:abc:my-Agent",
		"oui:ABC123:my-controller",
		"cid:3AA3F8:my-controller-1",
		"pen:1234:controller_1",
		"fqdn::controller.example.com",
		"proto::my-Agent",
		"user:me:dev-1",
		"self::a%20b",
	}
	for _, id := range valid {
		if err := ValidateEndpointID(id); err != nil {
			t.Errorf("ValidateEndpointID(%q) returned unexpected error: %v", id, err)
		}
	}
	invalid := []string{
		"",
		"not-an-id",
		"foo:1:x",
		"uuid::",
		"uuid:abc:def",
		"self::" + strings.Repeat("a", 51),
		"self::has space",
		"self::caf\u00e9",
		"self::bad%2",
		"self::bad%ZZ",
		"oui:00256D:x",
		"oui:00256d:x",
		"pen:3561:x",
		"oui:XYZ123:x",
		"cid:123:x",
		" pen:123:x",
		"uuid::f81d4fae-7dec-11d0-a765-00a0c91e6bf6 ",
	}
	for _, id := range invalid {
		if err := ValidateEndpointID(id); err == nil {
			t.Errorf("ValidateEndpointID(%q) expected error, got nil", id)
		}
	}
}

func TestGenerateEndpointID(t *testing.T) {
	generated, err := GenerateEndpointID()
	if err != nil {
		t.Fatalf("GenerateEndpointID: %v", err)
	}
	if !strings.HasPrefix(generated, "uuid::") {
		t.Fatalf("generated endpoint id %q should start with uuid::", generated)
	}
	if err := ValidateEndpointID(generated); err != nil {
		t.Fatalf("generated id invalid: %v", err)
	}
}
