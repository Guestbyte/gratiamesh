package workspace

import "context"

type routineCtxKey struct{}

type routineExecPolicy struct {
	allowSandboxExec bool
}

// WithRoutineExecution marks ctx as a headless scheduled routine run.
func WithRoutineExecution(ctx context.Context, allowSandboxExec bool) context.Context {
	return context.WithValue(ctx, routineCtxKey{}, routineExecPolicy{allowSandboxExec: allowSandboxExec})
}

// RoutineExecutionFromContext reports whether ctx belongs to a scheduled routine and whether sandbox_exec is permitted.
func RoutineExecutionFromContext(ctx context.Context) (isRoutine bool, allowSandboxExec bool) {
	p, ok := ctx.Value(routineCtxKey{}).(routineExecPolicy)
	if !ok {
		return false, false
	}
	return true, p.allowSandboxExec
}
