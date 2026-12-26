package templates_test

import (
	"testing"

	"uspdesk/internal/repo/persistent/file"
	"uspdesk/internal/usecase/templates"
)

func TestTemplateCRUDAndPersistence(t *testing.T) {
	dir := t.TempDir()
	svc := templates.New(file.NewRequestTemplateStore(dir))

	validSet := `{"allow_partial":false,"update_objs":[{"obj_path":"Device.WiFi.Radio.1.","param_settings":[{"param":"Enable","value":"false"}]}]}`
	validSetUpdated := `{"allow_partial":true,"update_objs":[{"obj_path":"Device.WiFi.Radio.1.","param_settings":[{"param":"Enable","value":"true"}]}]}`

	created, err := svc.Create("WiFi channel", "set", validSet)
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || created.Name != "WiFi channel" || created.Op != "set" || created.Args != validSet {
		t.Fatalf("unexpected created template: %+v", created)
	}

	// A fresh service over the same directory sees the persisted template.
	reloaded := templates.New(file.NewRequestTemplateStore(dir))
	list, err := reloaded.List()
	if err != nil || len(list) != 1 || list[0].ID != created.ID {
		t.Fatalf("List after reload: %+v err=%v", list, err)
	}
	updated, err := reloaded.Update(created.ID, "WiFi radio", "set", validSetUpdated)
	if err != nil || updated.Name != "WiFi radio" || updated.Args != validSetUpdated {
		t.Fatalf("Update: %+v err=%v", updated, err)
	}
	if err := reloaded.Delete(created.ID); err != nil {
		t.Fatal(err)
	}
	list, err = reloaded.List()
	if err != nil || len(list) != 0 {
		t.Fatalf("List after delete: %+v err=%v", list, err)
	}
}

func TestTemplateValidation(t *testing.T) {
	svc := templates.New(file.NewRequestTemplateStore(t.TempDir()))
	cases := []struct {
		name              string
		nameArg, op, args string
	}{
		{"empty name", "  ", "get", `{}`},
		{"bad op", "x", "bogus", `{}`},
		{"invalid json", "x", "get", `{`},
		{"non-object json", "x", "get", `[]`},
		{"empty args", "x", "get", `  `},
		{"get empty param_paths", "x", "get", `{}`},
		{"get invalid path", "x", "get", `{"param_paths":["Device..Radio"]}`},
		{"set missing update_objs", "x", "set", `{"allow_partial":false}`},
		{"set invalid path", "x", "set", `{"allow_partial":false,"update_objs":[{"obj_path":"Device..Radio","param_settings":[]}]}`},
		{"operate missing command", "x", "operate", `{}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.Create(tc.nameArg, tc.op, tc.args); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
	if _, err := svc.Update("missing", "x", "get", `{}`); err == nil {
		t.Fatal("expected not found error")
	}
	if err := svc.Delete("missing"); err == nil {
		t.Fatal("expected not found error")
	}
}
