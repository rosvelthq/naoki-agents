package billing

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// Limit is a non-negative integer cap, or unlimited.
// JSON null means unlimited. JSON 0 means zero. Negative values are invalid.
type Limit struct {
	Value     int64
	Unlimited bool
}

// Limited returns a finite cap. value must be >= 0.
func Limited(value int64) (Limit, error) {
	if value < 0 {
		return Limit{}, fmt.Errorf("%w: limit must be non-negative", ErrInvalidEntitlement)
	}
	return Limit{Value: value}, nil
}

// Unlimited returns a cap that never rejects.
func Unlimited() Limit {
	return Limit{Unlimited: true}
}

// Allows reports whether current+requested may proceed.
// Equality is allowed: current 2 and limit 3 with requested 1 succeeds.
func (l Limit) Allows(current, requested int64) bool {
	if l.Unlimited {
		return true
	}
	return current+requested <= l.Value
}

func (l Limit) MarshalJSON() ([]byte, error) {
	if l.Unlimited {
		return []byte("null"), nil
	}
	return json.Marshal(l.Value)
}

func (l *Limit) UnmarshalJSON(data []byte) error {
	if l == nil {
		return fmt.Errorf("%w: nil limit", ErrInvalidEntitlement)
	}
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		*l = Unlimited()
		return nil
	}
	var value int64
	if err := json.Unmarshal(trimmed, &value); err != nil {
		return fmt.Errorf("%w: limit must be a non-negative integer or null", ErrInvalidEntitlement)
	}
	parsed, err := Limited(value)
	if err != nil {
		return err
	}
	*l = parsed
	return nil
}
