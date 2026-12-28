package notices

import "context"

func With(ctx context.Context, notice string) context.Context {
	return context.WithValue(ctx, contextKey{}, notice)
}

func Of(ctx context.Context) string {
	notice, _ := ctx.Value(contextKey{}).(string)
	return notice
}
