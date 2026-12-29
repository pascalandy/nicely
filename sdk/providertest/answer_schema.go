package providertest

import "github.com/pascalandy/nicely/sdk/contract"

func validate(schema map[string]any, answer string) error {
	v, err := contract.Compile(schema)
	if err != nil {
		return err
	}
	return v.Validate([]byte(answer))
}
