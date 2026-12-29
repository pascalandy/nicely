package contract

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// schemaURL names the schema that Compile checks. A relative name
// would resolve against the working folder as a file URL, and a % in its
// path stopped ncly at startup (#423).
const schemaURL = "urn:nicely:schema.json"

// Validator checks JSON answers against one compiled schema.
type Validator struct{ schema *jsonschema.Schema }

// Compile prepares a draft 2020-12 schema without fetching external resources.
func Compile(schema map[string]any) (*Validator, error) {
	if dialect, declared := schema["$schema"]; declared && dialect != SchemaDialect {
		return nil, errors.New("schema: only draft 2020-12 is supported")
	}
	data, err := json.Marshal(schema)
	if err != nil {
		return nil, err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	c.UseLoader(noRemote{})
	if err := c.AddResource(schemaURL, doc); err != nil {
		return nil, err
	}
	compiled, err := c.Compile(schemaURL)
	if err != nil {
		return nil, err
	}
	return &Validator{schema: compiled}, nil
}

// Validate checks a single JSON value without rounding numbers to float64.
func (v *Validator) Validate(raw []byte) error {
	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("not JSON: %w", err)
	}
	return v.schema.Validate(value)
}

// noRemote refuses to load a schema, so that a reference outside the
// schema fails instead of reaching the network.
type noRemote struct{}

func (noRemote) Load(url string) (any, error) {
	return nil, errors.New("schema: no remote schema: " + url)
}
