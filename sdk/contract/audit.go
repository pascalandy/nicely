package contract

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// AuditManifest checks authoring requirements separately from format 1 admission.
func AuditManifest(m Manifest) []RuleError {
	var issues []RuleError
	for _, c := range m.Commands {
		if !m.Runs(c) || c.Result.Kind == ResultText {
			continue
		}
		path := strings.Join(c.Path, " ")
		for _, dry := range []bool{false, true} {
			_, schema := c.Answer(dry)
			name, missing := "schema", "extension.schema_missing"
			if dry {
				if schema == nil && !c.Modes.DryRun && (c.Effects == nil || !c.Effects.UserWrites) {
					continue
				}
				name, missing = "dry_run_schema", "extension.dry_run_schema_missing"
			}
			if schema == nil {
				issues = append(issues, RuleError{missing, map[string]any{"Path": path}})
				continue
			}
			// Parsed manifests already have resolved schemas. Apply the same reference rules to declarations built in Go.
			root, err := ResolveSchema(schema)
			if err != nil || root == nil {
				issues = append(issues, RuleError{"extension.schema", map[string]any{"Path": path, "Name": name}})
				continue
			}
			auditProperties(root, name, nil, func(location, key string) {
				issues = append(issues, RuleError{"extension.schema_missing_property", map[string]any{"Path": path, "Name": location, "Property": key}})
			})
			if dry && !completeDryRun(root) {
				issues = append(issues, RuleError{"extension.dry_run_schema_incomplete", map[string]any{"Path": path}})
			}
		}
	}
	return issues
}

func requiredKeys(schema map[string]any) []string {
	if keys, ok := schema["required"].([]string); ok {
		return keys
	}
	var keys []string
	for _, k := range list(schema["required"]) {
		if key, ok := k.(string); ok {
			keys = append(keys, key)
		}
	}
	return keys
}

func completeDryRun(schema map[string]any) bool {
	keys := requiredKeys(schema)
	props := table(schema["properties"])
	dry := table(props["dry_run"])
	return slices.Contains(keys, "dry_run") && slices.Contains(keys, "pending_checks") &&
		(dry["type"] == "boolean" || dry["const"] == true) && table(props["pending_checks"])["type"] == "array"
}

// Every allOf branch applies to this object, including references with sibling keywords.
func collectProperties(schema map[string]any, props map[string]bool) {
	for key, value := range table(schema["properties"]) {
		if constrained(table(value)) {
			props[key] = true
		}
	}
	for _, branch := range list(schema["allOf"]) {
		collectProperties(table(branch), props)
	}
}

func auditProperties(schema map[string]any, location string, inherited map[string]bool, missing func(string, string)) {
	if schema == nil {
		return
	}
	props := make(map[string]bool)
	maps.Copy(props, inherited)
	collectProperties(schema, props)
	for _, key := range requiredKeys(schema) {
		if !props[key] {
			missing(location, key)
		}
	}
	visit := func(keyword, path string, child any) {
		var parent map[string]bool
		switch keyword {
		case "allOf", "anyOf", "oneOf", "if", "then", "else", "dependentSchemas":
			parent = props
		case "not", "propertyNames":
			return
		}
		auditProperties(table(child), location+"."+path, parent, missing)
	}
	for _, keyword := range schemaMapKeywords {
		children := table(schema[keyword])
		for _, key := range slices.Sorted(maps.Keys(children)) {
			visit(keyword, keyword+"."+key, children[key])
		}
	}
	for _, keyword := range schemaKeywords {
		visit(keyword, keyword, schema[keyword])
	}
	for _, keyword := range schemaListKeywords {
		for i, child := range list(schema[keyword]) {
			visit(keyword, fmt.Sprintf("%s[%d]", keyword, i), child)
		}
	}
}

func constrained(schema map[string]any) bool {
	for _, keyword := range []string{"type", "const", "enum", "$ref", "anyOf", "oneOf", "allOf", "properties"} {
		if _, ok := schema[keyword]; ok {
			return true
		}
	}
	return false
}
