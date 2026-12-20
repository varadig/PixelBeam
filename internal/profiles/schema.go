package profiles

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	profiledata "pixelbeam/profiles"
)

type schema struct {
	Ref                  string             `json:"$ref"`
	Defs                 map[string]*schema `json:"$defs"`
	Type                 string             `json:"type"`
	Required             []string           `json:"required"`
	Properties           map[string]*schema `json:"properties"`
	AdditionalProperties json.RawMessage    `json:"additionalProperties"`
	Items                *schema            `json:"items"`
	Enum                 []any              `json:"enum"`
	MinProperties        int                `json:"minProperties"`
	MaxProperties        int                `json:"maxProperties"`
}

// Validate checks data against profiles/schema.json; kind is "os" or "device".
// Only the schema keywords that file uses are implemented.
func Validate(kind string, data []byte) error {
	raw, err := profiledata.FS.ReadFile("schema.json")
	if err != nil {
		return err
	}
	var root schema
	if err := json.Unmarshal(raw, &root); err != nil {
		return fmt.Errorf("schema.json: %w", err)
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	return root.validate(root.Defs[kind], v, "$")
}

func (root *schema) validate(s *schema, v any, at string) error {
	if s.Ref != "" {
		s = root.Defs[strings.TrimPrefix(s.Ref, "#/$defs/")]
	}
	if s.Enum != nil && !slices.Contains(s.Enum, v) {
		return fmt.Errorf("%s: %v is not one of %v", at, v, s.Enum)
	}
	ok := true
	switch s.Type {
	case "string":
		_, ok = v.(string)
	case "boolean":
		_, ok = v.(bool)
	case "integer":
		n, isNum := v.(float64)
		ok = isNum && n == math.Trunc(n)
	case "array":
		var list []any
		if list, ok = v.([]any); ok && s.Items != nil {
			for i, e := range list {
				if err := root.validate(s.Items, e, fmt.Sprintf("%s[%d]", at, i)); err != nil {
					return err
				}
			}
		}
	case "object":
		var obj map[string]any
		if obj, ok = v.(map[string]any); ok {
			return root.object(s, obj, at)
		}
	}
	if !ok {
		return fmt.Errorf("%s: want %s", at, s.Type)
	}
	return nil
}

func (root *schema) object(s *schema, obj map[string]any, at string) error {
	if len(obj) < s.MinProperties || (s.MaxProperties > 0 && len(obj) > s.MaxProperties) {
		return fmt.Errorf("%s: wrong number of keys", at)
	}
	for _, key := range s.Required {
		if _, ok := obj[key]; !ok {
			return fmt.Errorf("%s: missing %q", at, key)
		}
	}
	var extra *schema
	forbid := string(s.AdditionalProperties) == "false"
	if !forbid && len(s.AdditionalProperties) > 0 {
		if err := json.Unmarshal(s.AdditionalProperties, &extra); err != nil {
			return err
		}
	}
	for key, val := range obj {
		sub := s.Properties[key]
		if sub == nil {
			if forbid {
				return fmt.Errorf("%s: unknown key %q", at, key)
			}
			sub = extra
		}
		if sub != nil {
			if err := root.validate(sub, val, at+"."+key); err != nil {
				return err
			}
		}
	}
	return nil
}
