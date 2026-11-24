package service

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
)

const (
	codexExcludeHeader             = "x-codex-exclude"
	codexExcludeStreamFieldsHeader = "x-codex-exclude-stream-fields"
	codexExclusionsMaxBytes        = 512
)

// Only omissions actually used by Codex main are safe here. In particular,
// omitting total usage or completed encrypted items would corrupt accounting
// or replay. No default is injected on behalf of older clients.
var codexResponseExclusions = map[string]map[string]bool{
	codexExcludeHeader:             {"tools": true, "usage.attribution": true},
	codexExcludeStreamFieldsHeader: {"delta.sequence_number": true, "reasoning.added.encrypted_content": true},
}

func normalizeCodexResponseExclusions(headers http.Header, name string) (string, bool, error) {
	present, size := false, 0
	set := map[string]bool{}
	for key, values := range headers {
		if !strings.EqualFold(key, name) {
			continue
		}
		present = true
		for _, value := range values {
			size += len(value) + 1
			if size > codexExclusionsMaxBytes || strings.IndexFunc(value, func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0 {
				return "", true, fmt.Errorf("invalid %s header", name)
			}
			for _, field := range strings.Split(value, ",") {
				field = strings.TrimSpace(field)
				if field == "" {
					continue
				}
				if !codexResponseExclusions[name][field] {
					return "", true, fmt.Errorf("unsupported exclusion in %s header", name)
				}
				set[field] = true
			}
		}
	}
	fields := make([]string, 0, len(set))
	for field := range set {
		fields = append(fields, field)
	}
	sort.Strings(fields)
	return strings.Join(fields, ","), present, nil
}

// ValidateCodexResponseExclusionHeaders runs before admission/WS upgrade. The
// builders independently validate the final administrator-overridden headers.
func ValidateCodexResponseExclusionHeaders(headers http.Header) error {
	for name := range codexResponseExclusions {
		if _, _, err := normalizeCodexResponseExclusions(headers, name); err != nil {
			return err
		}
	}
	return nil
}

func copyCodexResponseExclusionHeaders(src, dst http.Header) error {
	for name := range codexResponseExclusions {
		value, present, err := normalizeCodexResponseExclusions(src, name)
		if err != nil {
			return err
		}
		if !present {
			continue
		}
		for key := range dst {
			if strings.EqualFold(key, name) {
				delete(dst, key)
			}
		}
		dst.Set(name, value)
	}
	return nil
}
