package commentpin

import (
	"bytes"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"io"
	"unicode/utf8"
)

const (
	ContextMaxJSONBytes = 4 << 10
	ContextMaxAncestors = 6
	ContextMaxComponent = 64
	ContextMaxTag       = 32
	ContextMaxID        = 64
	ContextMaxClass     = 64
	ContextMaxText      = 200
)

// Context identifies the picked element for later AI-assisted resolution.
// It is deliberately a closed, typed shape so arbitrary JSON cannot be
// persisted in comment pins.
type Context struct {
	Component string            `json:"component,omitempty"`
	Ancestors []ContextAncestor `json:"ancestors,omitempty"`
	Text      string            `json:"text,omitempty"`
}

type ContextAncestor struct {
	Tag       string `json:"tag"`
	ID        string `json:"id,omitempty"`
	Class     string `json:"cls,omitempty"`
	Component string `json:"component,omitempty"`
}

func (c *Context) Validate() error {
	if c == nil {
		return nil
	}
	if err := validateStringLength("component", c.Component, ContextMaxComponent); err != nil {
		return err
	}
	if len(c.Ancestors) > ContextMaxAncestors {
		return fmt.Errorf("comment pin context: ancestors must contain at most %d items", ContextMaxAncestors)
	}
	for i, ancestor := range c.Ancestors {
		if ancestor.Tag == "" {
			return fmt.Errorf("comment pin context: ancestors[%d].tag is required", i)
		}
		if err := validateStringLength(fmt.Sprintf("ancestors[%d].tag", i), ancestor.Tag, ContextMaxTag); err != nil {
			return err
		}
		if err := validateStringLength(fmt.Sprintf("ancestors[%d].id", i), ancestor.ID, ContextMaxID); err != nil {
			return err
		}
		if err := validateStringLength(fmt.Sprintf("ancestors[%d].cls", i), ancestor.Class, ContextMaxClass); err != nil {
			return err
		}
		if err := validateStringLength(fmt.Sprintf("ancestors[%d].component", i), ancestor.Component, ContextMaxComponent); err != nil {
			return err
		}
	}
	if err := validateStringLength("text", c.Text, ContextMaxText); err != nil {
		return err
	}
	encoded, err := json.Marshal(c)
	if err != nil {
		return fmt.Errorf("comment pin context: encode: %w", err)
	}
	if len(encoded) > ContextMaxJSONBytes {
		return fmt.Errorf("comment pin context: JSON must be at most %d bytes", ContextMaxJSONBytes)
	}
	return nil
}

func validateStringLength(name, value string, max int) error {
	if utf8.RuneCountInString(value) > max {
		return fmt.Errorf("comment pin context: %s must contain at most %d characters", name, max)
	}
	return nil
}

// UnmarshalJSON validates both the closed shape and all size limits. The
// strict decoder also applies to nested ancestors.
func (c *Context) UnmarshalJSON(data []byte) error {
	if len(data) > ContextMaxJSONBytes {
		return fmt.Errorf("comment pin context: JSON must be at most %d bytes", ContextMaxJSONBytes)
	}
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return fmt.Errorf("comment pin context: expected an object: %w", err)
	}
	for _, name := range []string{"component", "ancestors", "text"} {
		if raw, ok := fields[name]; ok && bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return fmt.Errorf("comment pin context: %s must not be null", name)
		}
	}
	type contextAlias Context
	var parsed contextAlias
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&parsed); err != nil {
		return fmt.Errorf("comment pin context: invalid shape: %w", err)
	}
	if err := ensureJSONEOF(dec); err != nil {
		return err
	}
	*c = Context(parsed)
	return c.Validate()
}

func (a *ContextAncestor) UnmarshalJSON(data []byte) error {
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return fmt.Errorf("comment pin context: ancestor must be an object")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return fmt.Errorf("comment pin context: ancestor must be an object: %w", err)
	}
	for _, name := range []string{"tag", "id", "cls", "component"} {
		if raw, ok := fields[name]; ok && bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return fmt.Errorf("comment pin context: ancestor %s must not be null", name)
		}
	}
	type ancestorAlias ContextAncestor
	var parsed ancestorAlias
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&parsed); err != nil {
		return fmt.Errorf("comment pin context: invalid ancestor shape: %w", err)
	}
	if err := ensureJSONEOF(dec); err != nil {
		return err
	}
	*a = ContextAncestor(parsed)
	if a.Tag == "" {
		return fmt.Errorf("comment pin context: ancestor tag is required")
	}
	return nil
}

func ensureJSONEOF(dec *json.Decoder) error {
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return fmt.Errorf("comment pin context: multiple JSON values")
		}
		return fmt.Errorf("comment pin context: invalid trailing JSON: %w", err)
	}
	return nil
}

// Value implements driver.Valuer for the nullable JSONB column.
func (c *Context) Value() (driver.Value, error) {
	if c == nil {
		return nil, nil
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return json.Marshal(c)
}

// Scan implements sql.Scanner for the nullable JSONB column.
func (c *Context) Scan(src any) error {
	if src == nil {
		*c = Context{}
		return nil
	}
	var data []byte
	switch value := src.(type) {
	case []byte:
		data = value
	case string:
		data = []byte(value)
	default:
		return fmt.Errorf("comment pin context: expected JSON bytes, got %T", src)
	}
	return json.Unmarshal(data, c)
}
