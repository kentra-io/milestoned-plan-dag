// Package schema embeds the published draft-2020-12 JSON Schema and shape-
// validates a plan YAML document against it.
//
// This is the shape tier of the two-tier validation (design D3): the JSON
// Schema covers structure for external consumers and live editor validation;
// the semantic DAG rules a JSON Schema cannot express land in a later milestone.
//
// Go's go:embed cannot reference a file outside the embedding package's
// directory tree, so the published schema at ../../schema/plan.schema.json is
// mirrored here as plan.schema.json and embedded. TestEmbeddedMatchesPublished
// guards the two copies against drift.
package schema

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

//go:embed plan.schema.json
var planSchemaJSON []byte

// PlanSchemaJSON returns the embedded draft-2020-12 JSON Schema bytes.
func PlanSchemaJSON() []byte {
	out := make([]byte, len(planSchemaJSON))
	copy(out, planSchemaJSON)
	return out
}

// Compiled returns the compiled embedded plan schema.
func Compiled() (*node, error) {
	return compileFrom(planSchemaJSON)
}

// Validate shape-validates a raw plan YAML document against the embedded
// draft-2020-12 JSON Schema, returning a non-nil error naming the shape
// violation when the document does not conform.
func Validate(planYAML []byte) error {
	sch, err := Compiled()
	if err != nil {
		return err
	}
	inst, err := toInstance(planYAML)
	if err != nil {
		return err
	}
	if violations := sch.check("", inst); len(violations) > 0 {
		return fmt.Errorf("plan does not conform to the plan schema:\n- %s", strings.Join(violations, "\n- "))
	}
	return nil
}

// toInstance decodes plan YAML into the types encoding/json produces, which check expects.
func toInstance(planYAML []byte) (any, error) {
	var doc any
	if err := yaml.Unmarshal(planYAML, &doc); err != nil {
		return nil, fmt.Errorf("parse plan yaml: %w", err)
	}
	jsonBytes, err := json.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("normalize plan to json: %w", err)
	}
	var inst any
	if err := json.Unmarshal(jsonBytes, &inst); err != nil {
		return nil, fmt.Errorf("decode plan instance: %w", err)
	}
	return inst, nil
}
