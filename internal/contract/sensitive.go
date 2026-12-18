package contract

import (
	"encoding/json"
	"regexp"
)

var credential = regexp.MustCompile(`(?i)(-----BEGIN [A-Z ]*PRIVATE KEY-----|\b(?:sk-[a-zA-Z0-9_-]{16,}|gh[pousr]_[a-zA-Z0-9]{16,}|glpat-[a-zA-Z0-9_-]{10,})|\bbearer\s+\S+|(?:password|пароль|secret|токен|token|api[_ -]?key|одноразовый код|otp)["']?\s*[:=]\s*\S+)`)

func Sensitive(text string) bool {
	if credential.MatchString(text) {
		return true
	}
	var values []string
	if json.Unmarshal([]byte(text), &values) == nil {
		for _, v := range values {
			if credential.MatchString(v) {
				return true
			}
		}
	}
	return false
}

func ContainsSensitive(values []any) bool {
	for _, v := range values {
		if _, blob := v.([]byte); blob {
			return true
		}
		if text, ok := v.(string); ok && Sensitive(text) {
			return true
		}
	}
	return false
}
