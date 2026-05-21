package definition

func hasObjectFields(s ToolSchema) bool {
	return s.Properties != nil || len(s.Required) > 0 || s.AdditionalProperties != nil
}

func hasArrayFields(s ToolSchema) bool {
	return s.Items != nil || s.MinItems != nil || s.MaxItems != nil
}

func hasStringFields(s ToolSchema) bool {
	return s.MinLength != nil || s.MaxLength != nil || s.Pattern != "" || s.Format != ""
}

func hasNumberFields(s ToolSchema) bool {
	return s.Minimum != nil || s.Maximum != nil
}
