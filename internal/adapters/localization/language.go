package localization

import (
	"context"
	"strings"
)

type Language string

const (
	Russian Language = "ru"
	English Language = "en"
)

type contextKey struct{}

func WithLanguage(ctx context.Context, language string) context.Context {
	if language == "en" {
		return context.WithValue(ctx, contextKey{}, English)
	}
	return context.WithValue(ctx, contextKey{}, Russian)
}

func From(ctx context.Context) Language {
	if ctx != nil && ctx.Value(contextKey{}) == English {
		return English
	}
	return Russian
}

func First(languages []Language) Language {
	if len(languages) > 0 && languages[0] == English {
		return English
	}
	return Russian
}

func (l Language) Text(key string) string {
	if l != English {
		return key
	}
	trimmed := strings.TrimSpace(key)
	value, ok := english[trimmed]
	if !ok {
		return key
	}
	return strings.Replace(key, trimmed, value, 1)
}
