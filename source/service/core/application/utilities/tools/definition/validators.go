package definition

import (
	"fmt"
	"regexp"
)

var snakeCaseToolName = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)

func (d ToolDefinition) Validate() error {
	if d.Name == "" {
		return fmt.Errorf("tool name is required")
	}
	if !snakeCaseToolName.MatchString(d.Name) {
		return fmt.Errorf("tool name %q must be snake_case", d.Name)
	}
	return d.Parameters.Validate()
}

func (s ToolSchema) Validate() error {
	return validateSchema(s, "$")
}

func validateSchema(s ToolSchema, path string) error {
	if s.Type == "" {
		return fmt.Errorf("%s: type is required", path)
	}

	switch s.Type {
	case SchemaObject:
		if s.Items != nil || s.MinItems != nil || s.MaxItems != nil {
			return fmt.Errorf("%s: object cannot define array fields", path)
		}
		if err := validateRequired(s, path); err != nil {
			return err
		}
		for name, prop := range s.Properties {
			if prop == nil {
				return fmt.Errorf("%s.properties.%s: schema is nil", path, name)
			}
			if err := validateSchema(*prop, path+".properties."+name); err != nil {
				return err
			}
		}

	case SchemaArray:
		if s.Items == nil {
			return fmt.Errorf("%s: array must define items", path)
		}
		if s.Properties != nil || len(s.Required) > 0 || s.AdditionalProperties != nil {
			return fmt.Errorf("%s: array cannot define object fields", path)
		}
		if err := validateSchema(*s.Items, path+".items"); err != nil {
			return err
		}

	case SchemaString:
		if hasObjectFields(s) || hasArrayFields(s) || hasNumberFields(s) {
			return fmt.Errorf("%s: string has incompatible fields", path)
		}

	case SchemaInteger, SchemaNumber:
		if hasObjectFields(s) || hasArrayFields(s) || hasStringFields(s) {
			return fmt.Errorf("%s: number has incompatible fields", path)
		}

	case SchemaBoolean:
		if hasObjectFields(s) || hasArrayFields(s) || hasStringFields(s) || hasNumberFields(s) {
			return fmt.Errorf("%s: boolean has incompatible fields", path)
		}

	default:
		return fmt.Errorf("%s: unsupported type %q", path, s.Type)
	}

	return nil
}

func validateRequired(s ToolSchema, path string) error {
	if len(s.Required) == 0 {
		return nil
	}
	if s.Properties == nil {
		return fmt.Errorf("%s: required fields need properties", path)
	}
	for _, key := range s.Required {
		if _, ok := s.Properties[key]; !ok {
			return fmt.Errorf("%s: required field %q is not defined in properties", path, key)
		}
	}
	return nil
}
