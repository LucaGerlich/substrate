package forms

import "github.com/lucagerlich/substrate/internal/content"

// FormSchema represents a form definition extracted from page frontmatter.
type FormSchema struct {
	ID     string  `json:"id"`
	Fields []Field `json:"fields"`
	Submit string  `json:"submit"`
}

// Field describes a single input within a form schema.
type Field struct {
	Name     string   `json:"name"`
	Type     string   `json:"type"`     // "text", "email", "textarea", "select"
	Required bool     `json:"required"`
	Options  []string `json:"options"`  // for select type
}

// ParseSchema extracts a form schema from a page's Extra frontmatter.
// Returns nil if the page has no "form" key in Extra.
func ParseSchema(page *content.Page) *FormSchema {
	if page.Extra == nil {
		return nil
	}

	raw, ok := page.Extra["form"]
	if !ok {
		return nil
	}

	formMap, ok := raw.(map[string]any)
	if !ok {
		return nil
	}

	schema := &FormSchema{}

	if id, ok := formMap["id"].(string); ok {
		schema.ID = id
	}

	if submit, ok := formMap["submit"].(string); ok {
		schema.Submit = submit
	}

	rawFields, ok := formMap["fields"]
	if !ok {
		return schema
	}

	fieldSlice, ok := rawFields.([]any)
	if !ok {
		return schema
	}

	for _, rawField := range fieldSlice {
		fieldMap, ok := rawField.(map[string]any)
		if !ok {
			continue
		}

		field := Field{}

		if name, ok := fieldMap["name"].(string); ok {
			field.Name = name
		}

		if typ, ok := fieldMap["type"].(string); ok {
			field.Type = typ
		}

		if req, ok := fieldMap["required"].(bool); ok {
			field.Required = req
		}

		if opts, ok := fieldMap["options"].([]any); ok {
			for _, o := range opts {
				if s, ok := o.(string); ok {
					field.Options = append(field.Options, s)
				}
			}
		}

		schema.Fields = append(schema.Fields, field)
	}

	return schema
}
