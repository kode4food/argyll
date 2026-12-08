package generator

import (
	"errors"
	"fmt"
	"strings"
)

type (
	// Options are the key:value settings of an argyll tag or directive
	Options []Option

	// Option is a single key:value setting
	Option struct {
		Key   string
		Value string
	}

	// Head is the leading value of a tag or directive, the name it declares and the `(in) -> (out)`
	// attribute spec only a wrap accepts
	Head struct {
		Name  string
		Attrs string
	}
)

const (
	optionSeparator = ";"
	optionAssign    = ":"
	arrow           = "->"
)

var (
	ErrBadOption = errors.New("invalid argyll option")
)

// SplitHead divides the leading value into the name and attribute spec its caller allows
func SplitHead(text string) Head {
	cut := len(text)
	if i := strings.Index(text, "("); i >= 0 {
		cut = i
	}
	if i := strings.Index(text, arrow); i >= 0 && i < cut {
		cut = i
	}
	return Head{
		Name:  strings.TrimSpace(text[:cut]),
		Attrs: strings.TrimSpace(text[cut:]),
	}
}

// ParseOptions splits a tag or a directive into the leading value naming the thing and the
// semicolon separated key:value options configuring it. A leading segment keyed by a property is
// an option, and any other leading segment is the value, so a qualified name such as
// urn:acme:billing/order can lead
func ParseOptions(text string) (string, Options, error) {
	head, rest, _ := strings.Cut(text, optionSeparator)
	if key, _, ok := strings.Cut(head, optionAssign); ok && isProp(strings.TrimSpace(key)) {
		head = ""
		rest = text
	}
	opts, err := parseOptionList(rest)
	if err != nil {
		return "", nil, err
	}
	return strings.TrimSpace(head), opts, nil
}

// parseOptionList reads semicolon separated key:value options with no leading value, for the
// directives whose keys name Attributes rather than properties
func parseOptionList(text string) (Options, error) {
	var opts Options
	for o := range strings.SplitSeq(text, optionSeparator) {
		if strings.TrimSpace(o) == "" {
			continue
		}
		key, value, ok := strings.Cut(o, optionAssign)
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if !ok || key == "" || value == "" {
			return nil, fmt.Errorf("%w: %q is not key%svalue",
				ErrBadOption, strings.TrimSpace(o), optionAssign)
		}
		opts = append(opts, Option{
			Key:   key,
			Value: value,
		})
	}
	return opts, nil
}

// isProp reports whether a key names a property that a tag or directive sets
func isProp(key string) bool {
	return key == roleProp || key == timeoutProp ||
		hasKey(stepSetters, key) || hasKey(httpSetters, key) ||
		hasKey(workSetters, key) || hasKey(attrSetters, key)
}

func hasKey[V any](m map[string]V, key string) bool {
	_, ok := m[key]
	return ok
}
