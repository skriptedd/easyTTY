package automation

import (
	"strings"
	"testing"
	"time"
)

func TestExpandPlaceholders(t *testing.T) {
	vars := mergeVars(BuiltinVars("sw1", "10.0.0.1", "admin", time.Date(2026, 12, 6, 2, 0, 0, 0, time.Local)), map[string]string{"VLAN": "20"})
	got, err := Expand("interface vlan {{ vlan }}\n description {{session}} ({{host}}) {{date}} {{time}}", vars)
	if err != nil || got != "interface vlan 20\n description sw1 (10.0.0.1) 2026-12-06 02:00" {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := Expand("vlan {{vlan}} name {{name}}", map[string]string{"vlan": "1"}); err == nil || !strings.Contains(err.Error(), "{{name}}") {
		t.Errorf("missing value: %v", err)
	}
	if _, err := Expand("x {{v}}", map[string]string{"v": "1\nreload"}); err == nil {
		t.Error("a value with a line break must never reach a device")
	}
	if p := Placeholders("{{vlan}} {{session}} {{Vlan}} {{port}} {{ host }}"); strings.Join(p, ",") != "vlan,port" {
		t.Errorf("placeholders = %v", p)
	}
	if got, _ := Expand("no placeholders {here}", nil); got != "no placeholders {here}" {
		t.Errorf("plain text changed: %q", got)
	}
}

func TestTaskNeedsPlaceholderValues(t *testing.T) {
	task := Task{Name: "VLAN", SessionIDs: []string{"s1"}, Commands: "vlan {{vlan}}\n name {{name}}", Vars: map[string]string{"vlan": "20", "old": "x"}}
	if err := task.Validate(); err == nil || !strings.Contains(err.Error(), "{{name}}") {
		t.Fatalf("missing value accepted: %v", err)
	}
	task.Vars["name"] = " Gäste "
	if err := task.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(task.Vars) != 2 || task.Vars["name"] != "Gäste" {
		t.Errorf("vars kept: %v (unused ones dropped, values trimmed)", task.Vars)
	}
	if o := task.Options(); o.Vars["vlan"] != "20" {
		t.Errorf("options carry the vars: %v", o.Vars)
	}
}
