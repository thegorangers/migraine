package prompt_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"

	"github.com/thegorangers/migraine/internal/utils/prompt"
)

func TestPrompt_Prompt(t *testing.T) {
	t.Parallel()

	type testCase[T comparable] struct {
		name string
		p    *prompt.Prompt[T]
		want T
	}

	tests := []testCase[string]{
		{
			name: "What is your name? (Nik)",
			p: prompt.New(
				prompt.WithReader[string](strings.NewReader("nik\n")),
				prompt.WithDefaultValue("Anonymous"),
				prompt.WithMessage[string]("What is your name?"),
				prompt.WithChallenge(func(s string) string {
					return cases.Title(language.Und).String(strings.TrimSpace(strings.ToLower(s)))
				}),
			),
			want: "Nik",
		},
		{
			name: "What is your name? (anonymous)",
			p: prompt.New(
				prompt.WithDefaultValue("anonymous"),
				prompt.WithMessage[string]("What is your name?"),
			),
			want: "anonymous",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.p.Prompt(t.Context()))
		})
	}
}

func TestPrompt_Get(t *testing.T) {
	t.Parallel()

	type testCase[T comparable] struct {
		name string
		p    *prompt.Prompt[T]
		want T
	}

	tests := []testCase[string]{
		{
			name: "What is your name? (Anonymous)",
			p: prompt.New(
				prompt.WithReader[string](strings.NewReader("nik\n")),
				prompt.WithDefaultValue("Anonymous"),
				prompt.WithMessage[string]("What is your name?"),
				prompt.WithChallenge(func(s string) string {
					return cases.Title(language.Und).String(strings.TrimSpace(strings.ToLower(s)))
				}),
			),
			want: "Anonymous",
		},
		{
			name: "What is your name? [empty]",
			p: prompt.New(
				prompt.WithMessage[string]("What is your name?"),
			),
			want: "",
		},
		{
			name: "What is your name? (Nik)",
			p: prompt.New(
				prompt.WithReader[string](strings.NewReader("nik\n")),
				prompt.WithMessage[string]("What is your name?"),
				prompt.WithChallenge(func(s string) string {
					return cases.Title(language.Und).String(strings.TrimSpace(strings.ToLower(s)))
				}),
			),
			want: "Nik",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.p.Get(t.Context()))
		})
	}
}
