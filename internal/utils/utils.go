package utils

import (
	"crypto/sha256"
	"encoding/base64"
	"os"
)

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
