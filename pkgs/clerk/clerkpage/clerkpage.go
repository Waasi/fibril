package clerkpage

import (
	"context"
	"encoding/base64"
	"strings"
)

func With(ctx context.Context, settings Settings) context.Context {
	return context.WithValue(ctx, contextKey{}, settings)
}

func Of(ctx context.Context) Settings {
	settings, _ := ctx.Value(contextKey{}).(Settings)
	return settings
}

func hostOf(publishableKey string) (string, error) {
	parts := strings.SplitN(publishableKey, "_", 3)
	if len(parts) != 3 || parts[0] != "pk" {
		return "", ErrInvalidKey
	}
	decoded, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(parts[2], "="))
	host, isComplete := strings.CutSuffix(string(decoded), "$")
	if err != nil || !isComplete || host == "" {
		return "", ErrInvalidKey
	}
	return host, nil
}
