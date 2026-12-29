package schema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// node is the subset of draft 2020-12 that the plan schema uses. compileFrom rejects any other keyword.
type node struct {
	Schema      string           `json:"$schema"`
	ID          string           `json:"$id"`
	Title       string           `json:"title"`
	Description string           `json:"description"`
	Defs        map[string]*node `json:"$defs"`

	Ref                  string           `json:"$ref"`
	Type                 string           `json:"type"`
	Required             []string         `json:"required"`
	Properties           map[string]*node `json:"properties"`
	AdditionalProperties *bool            `json:"additionalProperties"`
	MinProperties        int              `json:"minProperties"`
	Items                *node            `json:"items"`
	MinItems             int              `json:"minItems"`
	MinLength            int              `json:"minLength"`
	Pattern              string           `json:"pattern"`
	Minimum              *float64         `json:"minimum"`
	OneOf                []*node          `json:"oneOf"`

	target  *node
	pattern *regexp.Regexp
}

// compileFrom parses a schema, resolves its references and compiles its patterns.
func compileFrom(schemaJSON []byte) (*node, error) {
	dec := json.NewDecoder(bytes.NewReader(schemaJSON))
	dec.DisallowUnknownFields()
	var root node
	if err := dec.Decode(&root); err != nil {
		return nil, fmt.Errorf("parse json schema: %w", err)
	}
	if err := root.link(root.Defs); err != nil {
		return nil, fmt.Errorf("compile schema: %w", err)
	}
	return &root, nil
}

func (n *node) link(defs map[string]*node) error {
	if n.Ref != "" {
		if n.target = defs[strings.TrimPrefix(n.Ref, "#/$defs/")]; n.target == nil {
			return fmt.Errorf("unresolved $ref %q", n.Ref)
		}
	}
	switch n.Type {
	case "", "object", "array", "string", "integer":
	default:
		return fmt.Errorf("unsupported type %q", n.Type)
	}
	if n.Pattern != "" {
		re, err := regexp.Compile(n.Pattern)
		if err != nil {
			return err
		}
		n.pattern = re
	}
	children := slices.Concat(slices.Collect(maps.Values(n.Defs)), slices.Collect(maps.Values(n.Properties)), n.OneOf)
	if n.Items != nil {
		children = append(children, n.Items)
	}
	for _, c := range children {
		if err := c.link(defs); err != nil {
			return err
		}
	}
	return nil
}

// check returns every violation in v, a value decoded by encoding/json; at is its JSON pointer.
func (n *node) check(at string, v any) []string {
	var out []string
	fail := func(format string, args ...any) {
		out = append(out, fmt.Sprintf("at '%s': ", at)+fmt.Sprintf(format, args...))
	}
	if n.target != nil {
		out = append(out, n.target.check(at, v)...)
	}
	if got := typeOf(v); n.Type != "" && got != n.Type && !(n.Type == "integer" && isInteger(v)) {
		fail("got %s, want %s", got, n.Type)
		return out
	}
	switch v := v.(type) {
	case map[string]any:
		if len(v) < n.MinProperties {
			fail("minProperties: got %d, want %d", len(v), n.MinProperties)
		}
		var missing, extra []string
		for _, k := range n.Required {
			if _, ok := v[k]; !ok {
				missing = append(missing, "'"+k+"'")
			}
		}
		if len(missing) == 1 {
			fail("missing property %s", missing[0])
		} else if len(missing) > 1 {
			fail("missing properties %s", strings.Join(missing, ", "))
		}
		for _, k := range slices.Sorted(maps.Keys(v)) {
			if p, ok := n.Properties[k]; ok {
				out = append(out, p.check(at+"/"+k, v[k])...)
			} else if n.AdditionalProperties != nil && !*n.AdditionalProperties {
				extra = append(extra, "'"+k+"'")
			}
		}
		if len(extra) > 0 {
			fail("additional properties %s not allowed", strings.Join(extra, ", "))
		}
	case []any:
		if len(v) < n.MinItems {
			fail("minItems: got %d, want %d", len(v), n.MinItems)
		}
		if n.Items != nil {
			for i, item := range v {
				out = append(out, n.Items.check(fmt.Sprintf("%s/%d", at, i), item)...)
			}
		}
	case string:
		if l := utf8.RuneCountInString(v); l < n.MinLength {
			fail("minLength: got %d, want %d", l, n.MinLength)
		}
		if n.pattern != nil && !n.pattern.MatchString(v) {
			fail("%q does not match pattern '%s'", v, n.Pattern)
		}
	case float64:
		if n.Minimum != nil && v < *n.Minimum {
			fail("minimum: got %v, want %v", v, *n.Minimum)
		}
	}
	if len(n.OneOf) > 0 {
		matched := 0
		var causes []string
		for _, alt := range n.OneOf {
			errs := alt.check(at, v)
			if len(errs) == 0 {
				matched++
			}
			causes = append(causes, errs...)
		}
		if matched == 0 {
			fail("'oneOf' failed, none matched\n  - %s", strings.ReplaceAll(strings.Join(causes, "\n- "), "\n", "\n  "))
		} else if matched > 1 {
			fail("'oneOf' failed, %d alternatives matched", matched)
		}
	}
	return out
}

func typeOf(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case string:
		return "string"
	case float64:
		return "number"
	case []any:
		return "array"
	default:
		return "object"
	}
}

func isInteger(v any) bool {
	f, ok := v.(float64)
	return ok && f == math.Trunc(f)
}
