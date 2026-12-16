package api

import (
	"encoding/json"
	"strings"
)

// RedactedPlaceholder replaces secret values in API responses. Clients may echo it
// back in PATCH payloads to keep the stored value unchanged.
const RedactedPlaceholder = "<redacted>"

// redactEnvJSON parses a stored env JSON object and masks every value.
func redactEnvJSON(raw string) map[string]string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var m map[string]string
	if err := json.Unmarshal([]byte(raw), &m); err != nil || len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k := range m {
		out[k] = RedactedPlaceholder
	}
	return out
}

// mergeMaskedEnv builds the new stored env JSON from an incoming map. Keys whose
// value equals RedactedPlaceholder keep their existing stored value; other keys
// are set as provided, and keys absent from the incoming map are removed.
func mergeMaskedEnv(existingRaw string, incoming map[string]string) (string, error) {
	existing := map[string]string{}
	if strings.TrimSpace(existingRaw) != "" {
		_ = json.Unmarshal([]byte(existingRaw), &existing)
	}
	out := make(map[string]string, len(incoming))
	for k, v := range incoming {
		if v == RedactedPlaceholder {
			if old, ok := existing[k]; ok {
				out[k] = old
			}
			continue
		}
		out[k] = v
	}
	if len(out) == 0 {
		return "", nil
	}
	b, err := json.Marshal(out)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
