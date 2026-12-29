package live

import (
	_ "embed"
	"strings"
)

// Use the same argument parser in the isolated harness and the offline review.
//
//go:embed command.go
var commandSource string

// The isolated harness uses the pinned SDK and emits observations from actual commands.
// It never reads caller credentials or accepts pre-recorded test events.
// Each assertion runs the command of its job in a fresh folder with every fixture.
// The sandbox gives the provider no network and no folder to write but that one.
var harness = harnessMain + harnessHelpers + commandSource[strings.Index(commandSource, "func declared("):]

// harnessHelpers holds pure helpers compiled into the generated live harness.
const harnessHelpers = `
type file struct { Exists bool; Prefix string ` + "`json:\",omitempty\"`" + `; Same bool ` + "`json:\",omitempty\"`" + `; SHA256 string ` + "`json:\",omitempty\"`" + ` }
type outcome struct { Exit int; Code string; Fields map[string]any; Files map[string]file ` + "`json:\",omitempty\"`" + ` }
type assertion struct { Job, ID string; Args []string; Expected outcome; Equal map[string]json.RawMessage ` + "`json:\",omitempty\"`" + ` }
type testCase struct { ID string; Skip bool; Assertions []assertion }
type input struct { Tool, Executable, Target string; Env, Sandbox []string; Hashes, Fixtures, Commands, Models map[string]string; Timeout time.Duration; Cases []testCase }
type observation struct { Job, ID string; Observed outcome; AuditSHA256 string; EqualDigest string ` + "`json:\",omitempty\"`" + `; EqualMatched bool ` + "`json:\",omitempty\"`" + ` }
func sum(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
type schemaKey struct {
	path         string
	dryRun       bool
	reportStdout bool
}

// validatorFor compiles and caches the AnswerSchema validator for one command mode.
func validatorFor(cache map[schemaKey]*contract.Validator, command contract.Command, dryRun, reportStdout bool) (*contract.Validator, error) {
	key := schemaKey{path: strings.Join(command.Path, " "), dryRun: dryRun, reportStdout: reportStdout}
	if v, ok := cache[key]; ok {
		return v, nil
	}
	kind, data := command.Answer(dryRun)
	if kind == "" {
		kind = contract.ResultObject
	}
	schema := contract.AnswerSchema(kind, data)
	if schema == nil {
		cache[key] = nil
		return nil, nil
	}
	if kind == contract.ResultReport && reportStdout {
		if required, ok := data["required"]; ok {
			schema["allOf"] = []any{map[string]any{"required": required}}
		}
	}
	v, err := contract.Compile(schema)
	if err != nil {
		return nil, err
	}
	cache[key] = v
	return v, nil
}

// checkEqual hashes canonical Equal expectations and checks answer.Line via JSON Schema const.
func checkEqual(equal map[string]json.RawMessage, line []byte) (string, bool, error) {
	if len(equal) == 0 {
		return "", false, nil
	}
	canonical := make(map[string]any, len(equal))
	props := make(map[string]any, len(equal))
	req := make([]any, 0, len(equal))
	for _, k := range slices.Sorted(maps.Keys(equal)) {
		dec := json.NewDecoder(bytes.NewReader(equal[k]))
		dec.UseNumber()
		var val any
		if err := dec.Decode(&val); err != nil {
			return "", false, fmt.Errorf("%s: invalid equal JSON", k)
		}
		if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
			return "", false, fmt.Errorf("%s: unexpected trailing JSON token", k)
		}
		canonical[k] = val
		props[k] = map[string]any{"const": equal[k]}
		req = append(req, k)
	}
	raw, err := json.Marshal(canonical)
	if err != nil {
		return "", false, err
	}
	v, err := contract.Compile(map[string]any{
		"$schema":    contract.SchemaDialect,
		"type":       "object",
		"required":   req,
		"properties": props,
	})
	if err != nil {
		return "", false, err
	}
	return sum(raw), v.Validate(line) == nil, nil
}

type keywordPather interface {
	KeywordPath() []string
}

// sanitizeSchemaError reports only schema and keyword locations, never instance locations or values.
func sanitizeSchemaError(err error) string {
	if err == nil {
		return ""
	}
	var parts []string
	seen := map[string]bool{}
	escapePtr := func(s string) string {
		return strings.ReplaceAll(strings.ReplaceAll(s, "~", "~0"), "/", "~1")
	}
	var walk func(v reflect.Value)
	walk = func(v reflect.Value) {
		if !v.IsValid() || len(parts) >= 5 {
			return
		}
		if v.Kind() == reflect.Interface || v.Kind() == reflect.Pointer {
			if v.IsNil() {
				return
			}
			walk(v.Elem())
			return
		}
		if v.Kind() != reflect.Struct {
			return
		}
		causes := v.FieldByName("Causes")
		if causes.IsValid() && causes.Kind() == reflect.Slice && causes.Len() > 0 {
			for i := 0; i < causes.Len(); i++ {
				walk(causes.Index(i))
			}
			return
		}
		schemaPtr := ""
		if su := v.FieldByName("SchemaURL"); su.IsValid() && su.Kind() == reflect.String {
			if _, frag, ok := strings.Cut(su.String(), "#"); ok {
				schemaPtr = strings.TrimSuffix(frag, "/")
			}
		}
		kw := "schema"
		var kwPath []string
		if ek := v.FieldByName("ErrorKind"); ek.IsValid() && !ek.IsNil() {
			if kp, ok := ek.Interface().(keywordPather); ok {
				kwPath = kp.KeywordPath()
			}
			if len(kwPath) == 0 {
				t := ek.Elem().Type()
				if t.Kind() == reflect.Pointer {
					t = t.Elem()
				}
				kw = t.Name()
			}
		}
		if len(kwPath) > 0 {
			var segs []string
			for _, p := range kwPath {
				segs = append(segs, escapePtr(p))
			}
			kw = schemaPtr + "/" + strings.Join(segs, "/")
		} else if schemaPtr != "" {
			kw = schemaPtr + " (" + kw + ")"
		}
		entry := fmt.Sprintf("keyword %s", kw)
		if !seen[entry] {
			seen[entry] = true
			parts = append(parts, entry)
		}
	}
	walk(reflect.ValueOf(err))
	if len(parts) == 0 {
		return "answer does not match schema"
	}
	return strings.Join(parts, "; ")
}

// inspectFile streams a regular file to compute its prefix and SHA-256 without loading all bytes.
func inspectFile(full string, prefixLen int) (exists bool, pref, fileDigest string, err error) {
	f, err := os.Open(full)
	if errors.Is(err, fs.ErrNotExist) {
		return false, "", "", nil
	}
	if err != nil {
		return false, "", "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	var head []byte
	buf := make([]byte, 32*1024)
	for {
		n, rerr := f.Read(buf)
		if n > 0 {
			h.Write(buf[:n])
			if len(head) < prefixLen {
				head = append(head, buf[:min(n, prefixLen-len(head))]...)
			}
		}
		if errors.Is(rerr, io.EOF) {
			break
		}
		if rerr != nil {
			return false, "", "", rerr
		}
	}
	return true, hex.EncodeToString(head), fmt.Sprintf("%x", h.Sum(nil)), nil
}
`
