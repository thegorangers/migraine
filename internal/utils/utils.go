package utils

import (
	"crypto/sha256"
	"encoding/base64"
	"os"
	"slices"
	"unicode"
)

func CalcH1(content []byte) string {
	content = slices.DeleteFunc(content, func(b byte) bool {
		return unicode.IsSpace(rune(b))
	})

	sum := sha256.Sum256(content)

	return "h1:" + base64.StdEncoding.EncodeToString(sum[:])
}

func CalcH1ByPath(path string) (string, error) {
	b, err := os.ReadFile(path)

	return CalcH1(b), err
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
