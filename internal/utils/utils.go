package utils

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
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
	return fmt.Sprintf("h1:%s", encoded)
}
