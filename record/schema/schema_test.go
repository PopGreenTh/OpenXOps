package schema

import (
	"strings"
	"testing"
)

func TestEveryContractKindHasSchema(t *testing.T) {
	want := []string{"ou", "account", "cost", "project_tag_cost", "allocation", "change", "finding", "node", "focus_file"}
	for _, k := range want {
		if _, ok := ByKind[k]; !ok {
			t.Fatalf("missing schema for kind %q", k)
		}
	}
	if len(ByKind) != len(want) {
		t.Fatalf("ByKind has %d entries, want %d", len(ByKind), len(want))
	}
}

func TestEverySchemaRequiresTenant(t *testing.T) {
	for kind, sch := range ByKind {
		found := false
		for _, f := range sch.Fields {
			if f.Name == "tenant" {
				found = true
				if f.Type != TypeString || !f.Required {
					t.Errorf("kind %q: tenant must be a required string", kind)
				}
			}
		}
		if !found {
			t.Errorf("kind %q: no tenant field", kind)
		}
	}
}

func TestValidateMissingTenant(t *testing.T) {
	rec := map[string]any{"kind": "finding", "severity": "warning", "code": "x", "subject": "s", "message": "m", "command": "c"}
	check := map[string]struct{}{"finding": {}}
	err := Validate("f.jsonl", 3, rec, check)
	if err == nil || !strings.Contains(err.Error(), "f.jsonl:3:") || !strings.Contains(err.Error(), `"tenant"`) {
		t.Fatalf("error = %v, want missing tenant at f.jsonl:3", err)
	}
}

func TestValidateMissingField(t *testing.T) {
	rec := map[string]any{"kind": "finding", "severity": "warning", "code": "x", "subject": "s", "message": "m"}
	check := map[string]struct{}{"finding": {}}
	err := Validate("stdin", 2, rec, check)
	if err == nil {
		t.Fatal("expected missing command field")
	}
	if !strings.Contains(err.Error(), "stdin:2:") || !strings.Contains(err.Error(), `"command"`) {
		t.Fatalf("error = %v", err)
	}
}

func TestValidateWrongType(t *testing.T) {
	rec := map[string]any{
		"kind": "cost", "csp": "aws", "management_account": "1", "granularity": "monthly",
		"period": "2026-01", "metric": "UnblendedCost", "amount": "not-a-number", "currency": "USD",
		"estimated": false, "account_id": "1", "service": "s", "app_tag": "",
	}
	check := map[string]struct{}{"cost": {}}
	err := Validate("f.jsonl", 1, rec, check)
	if err == nil {
		t.Fatal("expected wrong type on amount")
	}
	if !strings.Contains(err.Error(), "f.jsonl:1:") || !strings.Contains(err.Error(), `"amount"`) {
		t.Fatalf("error = %v", err)
	}
}

func TestValidateExtraFieldPasses(t *testing.T) {
	rec := map[string]any{
		"kind": "finding", "severity": "warning", "code": "c", "subject": "s", "message": "m",
		"command": "cmd", "tenant": "testtnt", "extra": "allowed",
	}
	check := map[string]struct{}{"finding": {}}
	if err := Validate("stdin", 1, rec, check); err != nil {
		t.Fatal(err)
	}
}

func TestValidateUndeclaredKindSkipped(t *testing.T) {
	rec := map[string]any{"kind": "custom", "foo": 1}
	check := map[string]struct{}{"cost": {}}
	if err := Validate("stdin", 1, rec, check); err != nil {
		t.Fatal(err)
	}
}

var urnFields = []string{"business_unit_urn", "cost_center_urn", "project_urn", "app_urn", "environment_urn", "lz_urn", "ou_urn", "account_urn"}

func fieldOf(kind, name string) (Field, bool) {
	for _, f := range ByKind[kind].Fields {
		if f.Name == name {
			return f, true
		}
	}
	return Field{}, false
}

func TestURNFieldsRequiredOnAllocationOptionalOnCost(t *testing.T) {
	for _, name := range urnFields {
		f, ok := fieldOf("allocation", name)
		if !ok || f.Type != TypeString || !f.Required {
			t.Errorf("allocation.%s = %+v, want a required string", name, f)
		}
		f, ok = fieldOf("cost", name)
		if !ok || f.Type != TypeString || f.Required {
			t.Errorf("cost.%s = %+v, want an optional string", name, f)
		}
	}
	if f, ok := fieldOf("cost", "service_urn"); !ok || f.Required || f.Type != TypeString {
		t.Errorf("cost.service_urn = %+v, want an optional string", f)
	}
	if _, ok := fieldOf("allocation", "service_urn"); ok {
		t.Error("allocation must not have service_urn")
	}
}

func TestValidateAllocationMissingURN(t *testing.T) {
	rec := map[string]any{
		"kind": "allocation", "account_id": "1", "account_name": "a", "lz": "main", "ou_path": "/", "project": "p",
		"app": "a", "environment": "e", "business_unit": "b", "cost_center": "c", "app_rule": "r", "environment_rule": "r",
		"shared": false, "tenant": "testtnt",
	}
	check := map[string]struct{}{"allocation": {}}
	err := Validate("m.jsonl", 4, rec, check)
	if err == nil || !strings.Contains(err.Error(), "m.jsonl:4:") || !strings.Contains(err.Error(), "_urn") {
		t.Fatalf("error = %v, want a missing URN field at m.jsonl:4", err)
	}
	for _, name := range urnFields {
		rec[name] = "urn:tnt:testtnt"
	}
	if err := Validate("m.jsonl", 4, rec, check); err != nil {
		t.Fatal(err)
	}
}

func TestValidateCostWithoutURNsPasses(t *testing.T) {
	rec := map[string]any{
		"kind": "cost", "csp": "aws", "management_account": "1", "granularity": "monthly", "period": "2026-01",
		"metric": "UnblendedCost", "amount": 1.0, "currency": "USD", "estimated": false, "account_id": "1",
		"service": "s", "app_tag": "", "tenant": "testtnt",
	}
	if err := Validate("c.jsonl", 1, rec, map[string]struct{}{"cost": {}}); err != nil {
		t.Fatal(err)
	}
	rec["lz_urn"] = 5.0
	if err := Validate("c.jsonl", 1, rec, map[string]struct{}{"cost": {}}); err == nil {
		t.Fatal("a non-string URN must be rejected")
	}
}

func TestAccountJoinedFieldsOptionalStrings(t *testing.T) {
	for _, name := range []string{"joined_at", "joined_method"} {
		f, ok := fieldOf("account", name)
		if !ok || f.Type != TypeString || f.Required {
			t.Errorf("account.%s = %+v, want an optional string", name, f)
		}
	}
}

func TestNodeFieldsAllRequiredStrings(t *testing.T) {
	want := []string{"kind", "tenant", "csp", "type", "urn", "parent_urn", "code", "name", "ref_name", "ref_id", "path", "status", "joined_at", "joined_method"}
	// The 14 required fields, and the optional alias (D-057).
	if got := len(ByKind["node"].Fields); got != len(want)+1 {
		t.Fatalf("node has %d fields, want %d", got, len(want)+1)
	}
	for _, name := range want {
		f, ok := fieldOf("node", name)
		if !ok || f.Type != TypeString || !f.Required {
			t.Errorf("node.%s = %+v, want a required string", name, f)
		}
	}
}

func TestValidateNodeMissingField(t *testing.T) {
	rec := map[string]any{
		"kind": "node", "tenant": "testtnt", "csp": "aws", "type": "lzc", "urn": "urn:tnt:testtnt:lzc:main",
		"parent_urn": "", "code": "main", "name": "Main", "ref_name": "management", "ref_id": "111111111111", "path": "",
		"joined_at": "", "joined_method": "",
	}
	err := Validate("tree.jsonl", 3, rec, map[string]struct{}{"node": {}})
	if err == nil || !strings.Contains(err.Error(), "tree.jsonl:3:") || !strings.Contains(err.Error(), `"status"`) {
		t.Fatalf("error = %v, want a missing status at tree.jsonl:3", err)
	}
	rec["status"] = ""
	if err := Validate("tree.jsonl", 3, rec, map[string]struct{}{"node": {}}); err != nil {
		t.Fatal(err)
	}
}

// TestNodeRefNameIsRequiredButMayBeEmpty checks D-070: every node has a ref_name, "" when nothing
// is discovered and the taxonomy gives none.
func TestNodeRefNameIsRequiredButMayBeEmpty(t *testing.T) {
	rec := map[string]any{
		"kind": "node", "tenant": "testtnt", "csp": "aws", "type": "acc", "urn": "urn:tnt:testtnt:lzc:main:org:root:acc:x",
		"parent_urn": "urn:tnt:testtnt:lzc:main:org:root", "code": "x", "name": "x", "ref_id": "1", "path": "/",
		"status": "", "joined_at": "", "joined_method": "",
	}
	check := map[string]struct{}{"node": {}}
	err := Validate("tree.jsonl", 2, rec, check)
	if err == nil || !strings.Contains(err.Error(), `"ref_name"`) {
		t.Fatalf("a node without ref_name: error = %v, want a missing ref_name", err)
	}
	rec["ref_name"] = ""
	if err := Validate("tree.jsonl", 2, rec, check); err != nil {
		t.Fatalf("an empty ref_name must pass: %v", err)
	}
}

func TestNodeAliasIsAnOptionalString(t *testing.T) {
	f, ok := fieldOf("node", "alias")
	if !ok || f.Type != TypeString || f.Required {
		t.Fatalf("node.alias = %+v, want an optional string", f)
	}
	rec := map[string]any{
		"kind": "node", "tenant": "testtnt", "csp": "aws", "type": "lzc", "urn": "urn:tnt:testtnt:lzc:main",
		"parent_urn": "", "code": "main", "name": "Main", "ref_name": "management", "ref_id": "111111111111", "path": "",
		"status": "", "joined_at": "", "joined_method": "",
	}
	check := map[string]struct{}{"node": {}}
	if err := Validate("tree.jsonl", 1, rec, check); err != nil {
		t.Fatalf("a node without alias must pass: %v", err)
	}
	rec["alias"] = "prod-lz"
	if err := Validate("tree.jsonl", 1, rec, check); err != nil {
		t.Fatalf("a node with a string alias must pass: %v", err)
	}
	rec["alias"] = 5.0
	if err := Validate("tree.jsonl", 1, rec, check); err == nil {
		t.Fatal("a non-string alias must be rejected")
	}
}

func TestFocusFileSchema(t *testing.T) {
	check := map[string]struct{}{"focus_file": {}}
	rec := map[string]any{
		"kind": "focus_file", "tenant": "testtnt", "csp": "aws", "lz": "main", "management_account": "111111111111",
		"period": "2026-09", "path": "data/cache/aws/focus/111111111111/2026-09/a.parquet", "bytes": 1024.0, "closed": true,
	}
	if err := Validate("files.jsonl", 1, rec, check); err != nil {
		t.Fatalf("a complete focus_file must pass: %v", err)
	}
	for _, f := range ByKind["focus_file"].Fields {
		if f.Name == "kind" { // a record without a kind is not checked at all
			continue
		}
		if !f.Required {
			t.Errorf("focus_file.%s should be required", f.Name)
		}
		bad := map[string]any{}
		for k, v := range rec {
			if k != f.Name {
				bad[k] = v
			}
		}
		if err := Validate("files.jsonl", 2, bad, check); err == nil || !strings.Contains(err.Error(), `"`+f.Name+`"`) {
			t.Errorf("without %s: error = %v, want a missing field naming it", f.Name, err)
		}
	}
	rec["bytes"] = "big"
	if err := Validate("files.jsonl", 3, rec, check); err == nil {
		t.Error("a string bytes must fail")
	}
	rec["bytes"] = 1.0
	rec["closed"] = "yes"
	if err := Validate("files.jsonl", 4, rec, check); err == nil {
		t.Error("a string closed must fail")
	}
}

// TestFocusFieldsOnCostAreOptional checks that the FOCUS fields (D-014) are optional strings, so a
// cost record from `aws-cost` stays valid.
func TestFocusFieldsOnCostAreOptional(t *testing.T) {
	for _, tc := range []struct {
		kind   string
		fields []string
	}{{"cost", []string{"region", "feature_tag", "source"}}, {"project_tag_cost", []string{"source"}}} {
		for _, name := range tc.fields {
			f, ok := fieldOf(tc.kind, name)
			if !ok || f.Type != TypeString || f.Required {
				t.Errorf("%s.%s = %+v, want an optional string", tc.kind, name, f)
			}
		}
	}
}
