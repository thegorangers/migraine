package utils

import (
	"crypto/sha256"
	"encoding/base64"
	"os"
	"regexp"
	"strings"

	"github.com/thegorangers/migraine/internal/datastruct"
)

func ToPtr[T comparable](v T) *T {
	return &v
}

func FromPtr[T any](v *T) T {
	if v == nil {
		var dv T

		return dv
	}

	return *v
}

func CalcH1(content []byte) string {
	sum := sha256.Sum256(content)
	encoded := base64.StdEncoding.EncodeToString(sum[:])

	return "h1:" + encoded
}

func GetFileContent(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	return data, nil
}

func IsTxQuery(input string) bool {
	statements := strings.Split(input, ";")

	for _, stmt := range statements {
		stmt = strings.TrimSpace(strings.ToUpper(stmt))
		if stmt == "" {
			continue
		}

		for _, pattern := range datastruct.NonTxPatterns {
			re := regexp.MustCompile(`^\s*` + pattern)
			if re.MatchString(stmt) {
				return false
			}
		}
	}

	return true
}
