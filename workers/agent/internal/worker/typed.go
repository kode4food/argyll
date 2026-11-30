package worker

import (
	"context"
	"encoding/json"
	"maps"
)

// encodedConvo decodes the JSON-encoded string arguments of tools whose untyped properties were
// rewritten as strings, so tool handling sees the values the model meant
type encodedConvo struct {
	Convo
	encoded map[string][]string
}

const encodedDescription = "A JSON-encoded value"

// Turn decodes the encoded arguments of each call
func (c *encodedConvo) Turn(ctx context.Context) (Turn, error) {
	t, err := c.Convo.Turn(ctx)
	for i, call := range t.Calls {
		if names, ok := c.encoded[call.Name]; ok {
			t.Calls[i].Args = decodeEncoded(call.Args, names)
		}
	}
	return t, err
}

// open starts a conversation, encoding untyped tool properties for models that need typed tools
func (w *Worker) open(ch *Chat) (Convo, error) {
	caps := w.cfg.Capabilities[ModelKey{
		Provider: ch.Config.Provider,
		Model:    ch.Config.Model,
	}]
	if !caps.TypedTools {
		return w.provider.Open(ch)
	}
	tools, encoded := encodeUntyped(ch.Tools)
	typed := *ch
	typed.Tools = tools
	conv, err := w.provider.Open(&typed)
	if err != nil || len(encoded) == 0 {
		return conv, err
	}
	return &encodedConvo{
		Convo:   conv,
		encoded: encoded,
	}, nil
}

// encodeUntyped carries arguments without a single concrete type as JSON strings
func encodeUntyped(tools []ToolSpec) ([]ToolSpec, map[string][]string) {
	res := make([]ToolSpec, len(tools))
	encoded := map[string][]string{}
	for i, t := range tools {
		res[i] = t
		props, ok := t.Schema["properties"].(map[string]any)
		if !ok {
			continue
		}
		next, names := encodeProperties(props)
		if len(names) == 0 {
			continue
		}
		schema := maps.Clone(t.Schema)
		schema["properties"] = next
		res[i].Schema = schema
		encoded[t.Name] = names
	}
	return res, encoded
}

func encodeProperties(props map[string]any) (map[string]any, []string) {
	res := make(map[string]any, len(props))
	var names []string
	for name, prop := range props {
		if !hasConcreteType(prop) {
			desc := encodedDescription
			if p, ok := prop.(map[string]any); ok {
				if d, ok := p["description"].(string); ok && d != "" {
					desc += ": " + d
				}
			}
			res[name] = map[string]any{
				"type":        "string",
				"description": desc,
			}
			names = append(names, name)
			continue
		}
		res[name] = prop
	}
	return res, names
}

func hasConcreteType(schema any) bool {
	s, _ := schema.(map[string]any)
	switch typ, _ := s["type"].(string); typ {
	case "string", "number", "integer", "boolean", "null":
		return true
	case "array":
		return hasConcreteType(s["items"])
	case "object":
		if extra, ok := s["additionalProperties"]; ok && extra != false {
			return false
		}
		props, _ := s["properties"].(map[string]any)
		for _, p := range props {
			if !hasConcreteType(p) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

// decodeEncoded replaces each named string argument holding valid JSON with that JSON. Any other
// argument stays as the model sent it
func decodeEncoded(args json.RawMessage, names []string) json.RawMessage {
	var fields map[string]json.RawMessage
	if json.Unmarshal(args, &fields) != nil {
		return args
	}
	for _, name := range names {
		var s string
		if json.Unmarshal(fields[name], &s) == nil && json.Valid([]byte(s)) {
			fields[name] = json.RawMessage(s)
		}
	}
	res, err := json.Marshal(fields)
	if err != nil {
		return args
	}
	return res
}
