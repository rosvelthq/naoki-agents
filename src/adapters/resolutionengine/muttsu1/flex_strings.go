package muttsu1

import "encoding/json"

// FlexStrings is a []string that also accepts a single string from JSON.
// LLMs sometimes return "value" instead of ["value"] for array fields.
type FlexStrings []string

func (f *FlexStrings) UnmarshalJSON(data []byte) error {
	// Try array first.
	var arr []string
	if err := json.Unmarshal(data, &arr); err == nil {
		*f = arr
		return nil
	}
	// Fall back to single string.
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	if s != "" {
		*f = []string{s}
	} else {
		*f = nil
	}
	return nil
}
