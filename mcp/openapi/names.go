package openapi

import (
	"regexp"
	"slices"
	"strings"

	openapi "github.com/getkin/kin-openapi/openapi3"

	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/engine/pkg/util"
)

var (
	actionWords = util.SetOf(
		"by", "create", "delete", "find", "list", "lookup", "new", "search", "update", "upsert",
	)

	versionSegment = regexp.MustCompile(`^v[0-9]+$`)
	camelBoundary  = regexp.MustCompile(`([a-z0-9])([A-Z])`)
	nonWord        = regexp.MustCompile(`[^a-zA-Z0-9]+`)
)

func operationID(op *openapi.Operation, method, path string) api.StepID {
	if op.OperationID != "" {
		return api.StepID(slug(op.OperationID))
	}
	return api.StepID(slug(strings.ToLower(method) + "-" + strings.Trim(path, "/")))
}

func pathEntity(path string) string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	for _, part := range slices.Backward(parts) {
		if part == "" || isParamSegment(part) ||
			versionSegment.MatchString(part) {
			continue
		}
		part = slugWord(part)
		if strings.HasPrefix(part, "by_") {
			continue
		}
		if actionWords.Contains(part) {
			continue
		}
		return singularize(part)
	}
	return ""
}

func parameterEntity(path, name string) string {
	if name != "id" {
		return ""
	}
	parts := strings.Split(strings.Trim(path, "/"), "/")
	for i, part := range parts {
		if !isParamSegment(part) || strings.Trim(part, "{}") != name {
			continue
		}
		for j := i - 1; j >= 0; j-- {
			prev := slugWord(parts[j])
			if prev == "" || versionSegment.MatchString(prev) {
				continue
			}
			if actionWords.Contains(prev) {
				continue
			}
			return singularize(prev)
		}
	}
	return ""
}

func canonicalName(name, entity string) api.Name {
	n := slugWord(name)
	switch {
	case n == "id" && entity != "":
		return api.Name(entity + "_id")
	case strings.HasSuffix(n, "_id"):
		return api.Name(n)
	case strings.HasSuffix(n, "id") && len(n) > 2:
		n = strings.TrimSuffix(n, "id") + "_id"
		n = strings.Trim(n, "_")
	}
	return api.Name(n)
}

func singularize(s string) string {
	switch {
	case strings.HasSuffix(s, "ies") && len(s) > 3:
		return strings.TrimSuffix(s, "ies") + "y"
	case strings.HasSuffix(s, "ses") && len(s) > 3:
		return strings.TrimSuffix(s, "es")
	case strings.HasSuffix(s, "s") && len(s) > 1:
		return strings.TrimSuffix(s, "s")
	default:
		return s
	}
}

func pluralName(s string) string {
	if strings.HasSuffix(s, "s") {
		return s
	}
	if strings.HasSuffix(s, "y") && len(s) > 1 {
		return strings.TrimSuffix(s, "y") + "ies"
	}
	return s + "s"
}

func confidence(name, entity string) string {
	if name == "id" && entity != "" {
		return "high"
	}
	if strings.Contains(strings.ToLower(name), "id") {
		return "high"
	}
	if entity != "" {
		return "medium"
	}
	return "low"
}

func slug(s string) string {
	s = camelBoundary.ReplaceAllString(s, "${1}-${2}")
	s = nonWord.ReplaceAllString(strings.ToLower(s), "-")
	s = strings.Trim(s, "-")
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	return s
}

func slugWord(s string) string {
	return strings.ReplaceAll(slug(s), "-", "_")
}

func isParamSegment(s string) bool {
	return strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}")
}
