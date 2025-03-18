package utils

import (
	"strings"

	"github.com/thegorangers/migraine/internal/datastruct"
)

func SchemeFromURL(url string) (string, error) {
	if url == "" {
		return "", datastruct.ErrEmptyURL
	}

	i := strings.Index(url, ":")

	if i < 1 {
		return "", datastruct.ErrNoScheme
	}

	return url[0:i], nil
}
