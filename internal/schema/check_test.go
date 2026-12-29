package schema

import (
	"strings"
	"testing"
)

func TestViolations(t *testing.T) {
	const head = "schemaVersion: 0.5.0\nmilestones:\n"
	const ok = "  - {number: 1, goal: g, contract: {check: c, criteria: x, paths: []}}\n"
	for _, tc := range []struct{ name, doc, want string }{
		{"not a mapping", "[]", "at '': got array, want object"},
		{"empty document", "", "at '': got null, want object"},
		{"pattern", strings.Replace(head, "0.5.0", "v1", 1) + ok, `at '/schemaVersion': "v1" does not match pattern`},
		{"minItems", "schemaVersion: 0.5.0\nmilestones: []\n", "at '/milestones': minItems: got 0, want 1"},
		{"minimum", head + strings.Replace(ok, "number: 1", "number: 0", 1), "at '/milestones/0/number': minimum: got 0, want 1"},
		{"integer", head + strings.Replace(ok, "number: 1", "number: 1.5", 1), "at '/milestones/0/number': got number, want integer"},
		{"minLength", head + strings.Replace(ok, "goal: g", "goal: ''", 1), "at '/milestones/0/goal': minLength: got 0, want 1"},
		{"unknown key", head + strings.Replace(ok, "goal: g", "goal: g, extra: 1", 1), "at '/milestones/0': additional properties 'extra' not allowed"},
		{"ref", head + strings.Replace(ok, "goal: g", "goal: g, slug: A_b", 1), "at '/milestones/0/slug': \"A_b\" does not match pattern"},
		{"minProperties", head + strings.Replace(ok, "goal: g", "goal: g, deliverables: {}", 1), "minProperties: got 0, want 1"},
		{"oneOf", head + strings.Replace(ok, "criteria: x", "criteria: [{name: n}]", 1), "at '/milestones/0/contract/criteria/0': missing property 'then'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := Validate([]byte(tc.doc))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}

// A keyword that check does not enforce must fail to compile, not be ignored.
func TestUnsupportedSchemaRejected(t *testing.T) {
	for _, s := range []string{`{"maxLength": 3}`, `{"type": "number"}`, `{"$ref": "#/$defs/none"}`, `{"additionalProperties": {}}`} {
		if _, err := compileFrom([]byte(s)); err == nil {
			t.Errorf("compileFrom(%s) succeeded", s)
		}
	}
}
