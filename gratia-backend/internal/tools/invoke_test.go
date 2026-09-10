package tools

import (
	"testing"

	"gratia/internal/agents"

	"github.com/google/uuid"
)

func TestInvokeScopePrefixes(t *testing.T) {
	uid := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	tid := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	did := uuid.MustParse("44444444-4444-4444-4444-444444444444")

	ctx := WithHTTPInvokeScope(t.Context(), uid, tid, "add")
	scope, ok := agents.ToolInvocationScopeFromContext(ctx)
	if !ok || scope.RequestID != "thttp:"+uid.String() || scope.ToolID != tid {
		t.Fatalf("http scope=%+v ok=%v", scope, ok)
	}

	ctx = WithAdminTryScope(t.Context(), uid, tid, "add")
	scope, ok = agents.ToolInvocationScopeFromContext(ctx)
	if !ok || scope.RequestID != "ttry:"+uid.String() {
		t.Fatalf("try scope=%+v", scope)
	}

	ctx = WithWebhookToolScope(t.Context(), did, tid, "add")
	scope, ok = agents.ToolInvocationScopeFromContext(ctx)
	if !ok || scope.RequestID != "thook:"+did.String() {
		t.Fatalf("hook scope=%+v", scope)
	}
}

func TestInvoke_NilQueries(t *testing.T) {
	_, err := Invoke(t.Context(), nil, uuid.Nil, nil)
	if err == nil {
		t.Fatal("expected error")
	}
}
