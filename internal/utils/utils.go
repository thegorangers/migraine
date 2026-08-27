package utils

import (
	"crypto/sha256"
	"encoding/base64"
	"os"
	"slices"
	"unicode"
)

// CalcH1 is the legacy hash: it strips every whitespace byte before hashing.
//
// Kept as a verifier so migrations recorded as h1: keep verifying while the
// fleet migrates to h2 (see CalcH2). Do not use it to record new hashes: it
// conflates 'read only' with 'readonly' and mangles UTF-8, because the
// whitespace test is applied per byte rather than per rune.
func CalcH1(content []byte) string {
	stripped := slices.DeleteFunc(slices.Clone(content), func(b byte) bool {
		return unicode.IsSpace(rune(b))
	})

	sum := sha256.Sum256(stripped)

	return H1Prefix + base64.StdEncoding.EncodeToString(sum[:])
}

func CalcH1ByPath(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}

	return CalcH1(b), nil
}

func GetFileContent(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	return data, nil
}

func SliceDiff(a, b []string) []string {
	mb := make(map[string]struct{}, len(b))
	for _, val := range b {
		mb[val] = struct{}{}
	}

	var diff []string

	for _, val := range a {
		if _, found := mb[val]; !found {
			diff = append(diff, val)
		}
	}

	return diff
}
