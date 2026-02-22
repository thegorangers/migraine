package utils

import "strings"

// SanitizeString normalizes user input: trims, lowercases, replaces spaces with underscores.
func SanitizeString(s string) string {
	return strings.ReplaceAll(strings.TrimSpace(strings.ToLower(s)), " ", "_")
}
