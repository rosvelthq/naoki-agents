package ticket

import "fmt"

// ValidateConfidence checks values for persistence (AI / internal callers). Nil is valid (unset).
func ValidateConfidence(v *int) error {
	if v == nil {
		return nil
	}
	if *v < 0 || *v > 100 {
		return fmt.Errorf("confidence must be between 0 and 100")
	}
	return nil
}
