package utils

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"os"
	"strings"
)

// Hash prefixes name the algorithm, the way go.sum does it: the prefix is
// what makes a change of algorithm distinguishable from a change of content.
const (
	H1Prefix = "h1:"
	H2Prefix = "h2:"
)

// CalcH2 hashes the raw bytes of a migration file.
//
// Unlike CalcH1 it normalises nothing. Normalising was the source of two
// collisions — whitespace inside string literals ('read only' vs 'readonly')
// and bytewise UTF-8 mangling — and any parser-based normalisation would tie
// the hash to a grammar version and to postgresql alone.
//
// The cost is that reformatting a finalised migration breaks its hash. That
// is the intended reading: reformatting an applied migration is the mistake
// we are looking for.
func CalcH2(content []byte) string {
	sum := sha256.Sum256(content)

	return H2Prefix + base64.StdEncoding.EncodeToString(sum[:])
}

func CalcH2ByPath(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}

	return CalcH2(b), nil
}

// CalcByPath computes the hash of path using the algorithm named by prefix,
// so a recorded hash can be re-derived in its own representation.
func CalcByPath(prefix, path string) (string, error) {
	switch prefix {
	case H1Prefix:
		return CalcH1ByPath(path)
	case H2Prefix:
		return CalcH2ByPath(path)
	default:
		return "", fmt.Errorf("unknown hash algorithm %q", strings.TrimSuffix(prefix, ":"))
	}
}

// HashPrefix reports which algorithm produced recorded.
func HashPrefix(recorded string) (string, error) {
	switch {
	case strings.HasPrefix(recorded, H1Prefix):
		return H1Prefix, nil
	case strings.HasPrefix(recorded, H2Prefix):
		return H2Prefix, nil
	default:
		return "", fmt.Errorf("unrecognised hash %q: expected an %s or %s prefix", recorded, H1Prefix, H2Prefix)
	}
}

// HashMatchesFile reports whether the file at path still hashes to recorded.
//
// The hash is verified with the algorithm named by its own prefix, so an h1
// hash and an h2 hash of the same file are two representations of the same
// thing rather than a mismatch. Without this rule the first fmt after h2
// lands would declare every recorded hash in the fleet diverged.
func HashMatchesFile(recorded, path string) (bool, error) {
	prefix, err := HashPrefix(recorded)
	if err != nil {
		return false, err
	}

	actual, err := CalcByPath(prefix, path)
	if err != nil {
		return false, err
	}

	return actual == recorded, nil
}
