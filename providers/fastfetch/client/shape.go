package client

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
)

// shape checks the modules and the logo of a config as the flags of a command are checked. fastfetch
// skips what it does not know and still exits 0, or draws another logo. It returns the config to run.
func (c Client) shape(ctx context.Context, s scratch, root map[string]any) ([]byte, error) {
	if modules, given := root["modules"]; given {
		if err := c.checkModules(ctx, modules); err != nil {
			return nil, err
		}
	}
	if err := c.checkLogo(ctx, s, root); err != nil {
		return nil, err
	}
	data, err := json.Marshal(root)
	if err != nil {
		return nil, runtimeError()
	}
	return data, nil
}

// typed returns the name of a module, which is a text or an object with a type.
func typed(module any) (string, bool) {
	if object, isObject := module.(map[string]any); isObject {
		module = object["type"]
	}
	name, isText := module.(string)
	return name, isText
}

func (c Client) checkModules(ctx context.Context, value any) error {
	list, isList := value.([]any)
	if !isList {
		return configError("config_modules")
	}
	known, err := c.Modules(ctx)
	if err != nil {
		return err
	}
	for _, module := range list {
		name, isText := typed(module)
		if !isText {
			return configError("config_modules")
		}
		if !slices.ContainsFunc(known, func(m Module) bool { return strings.EqualFold(m.Name, name) }) {
			return &Error{Code: CodeModuleInvalid, Reason: "unknown_module", Value: name}
		}
	}
	return nil
}

// checkLogo gives fastfetch a copy of the file of a logo, because it expands variables and wildcards in a path.
func (c Client) checkLogo(ctx context.Context, s scratch, root map[string]any) error {
	var logo Logo
	object, isObject := root["logo"].(map[string]any)
	switch value := root["logo"].(type) {
	case nil:
		return nil
	case string:
		logo.Source = value
	case map[string]any:
		for key, field := range map[string]*string{"type": &logo.Type, "source": &logo.Source} {
			if given, has := value[key]; has && given != nil {
				text, isText := given.(string)
				if !isText {
					return configError("config_logo")
				}
				*field = text
			}
		}
	default:
		return configError("config_logo")
	}
	logo.Type = strings.ToLower(logo.Type)
	if logo.Type == typeCommandRaw || logo.Type == logoNone {
		return nil
	}
	if logo.Type == "auto" {
		logo.Type = ""
	}
	if strings.EqualFold(logo.Source, logoNone) && (logo.Type == "" || slices.Contains(namedLogos, logo.Type)) {
		return nil
	}
	if logo.Type == "" && logo.Source != "" {
		logo.Type = logoBuiltin
	}
	if logo.Type == "" {
		return nil
	}
	if !slices.Contains(slices.Concat(namedLogos, fileLogos, textLogos), logo.Type) {
		// An image needs the terminal and the checks of --logo. chafa and kitten are other programs.
		return &Error{Code: CodeLogoInvalid, Reason: "config_image", Value: logo.Type}
	}
	source, _, err := c.logoSource(ctx, s, logo)
	if err == nil && isObject && source != logo.Source {
		object["source"] = source
	}
	return err
}

// alias gives each module of a config that only has a form in text its form as a fact.
func alias(root map[string]any) {
	list, _ := root["modules"].([]any)
	for i, module := range list {
		name, _ := typed(module)
		other, isAlias := jsonAliases[strings.ToLower(name)]
		if !isAlias {
			continue
		}
		if object, isObject := module.(map[string]any); isObject {
			object["type"] = other
		} else {
			list[i] = other
		}
	}
}
