package tool

// AllReadOnly returns true when every tool in the slice is read-only.
func AllReadOnly(tools []Tool) bool {
	for _, t := range tools {
		if !t.ReadOnly {
			return false
		}
	}
	return true
}
