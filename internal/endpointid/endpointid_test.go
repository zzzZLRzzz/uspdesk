package endpointid

import (
	"os"
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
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
		if err := Validate(id); err != nil {
			t.Errorf("Validate(%q) sent unexpected error: %v", id, err)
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
		if err := Validate(id); err == nil {
			t.Errorf("Validate(%q) expected error, got nil", id)
		}
	}
}

func TestGenerateAndEditableFile(t *testing.T) {
	dir := t.TempDir()
	generated, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}
	if !strings.HasPrefix(generated, "uuid::") {
		t.Fatalf("generated endpoint id %q should start with uuid::", generated)
	}
	if err := Validate(generated); err != nil {
		t.Fatalf("generated id invalid: %v", err)
	}
	// Second load returns the same ID from disk.
	again, err := Load(dir)
	if err != nil || again != generated {
		t.Fatalf("Load = %q, %v; want %q", again, err, generated)
	}
	// Users can edit identity.json directly.
	custom := "self::my-controller"
	if err := Save(dir, custom); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load(dir)
	if err != nil || got != custom {
		t.Fatalf("Load after edit = %q, %v; want %q", got, err, custom)
	}
	// Invalid edit is rejected with a clear error and does not overwrite the file.
	if err := Save(dir, "bad id"); err == nil {
		t.Fatal("Save(invalid) should fail")
	}
	got, err = Load(dir)
	if err != nil || got != custom {
		t.Fatalf("file should remain unchanged, got %q, %v", got, err)
	}
	if _, err := os.Stat(Path(dir)); err != nil {
		t.Fatalf("identity.json missing: %v", err)
	}
}
