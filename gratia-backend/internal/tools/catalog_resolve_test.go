package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"gratia/internal/agents"
	"gratia/internal/auth"
	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestResolveBoundDPTolerant(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	q := db.New(pool)

	suffix := uuid.NewString()[:8]
	add := func(name string) db.GratiaDataProduct {
		t.Helper()
		dp, err := q.InsertDataProduct(ctx, db.InsertDataProductParams{
			Name: name, DisplayName: name, Version: "1.0.0", Status: "production",
			Kind: "entity", SourceType: "knowledge", SourceConfig: []byte("{}"), QualityRules: []byte("[]"),
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = pool.Exec(context.Background(), "DELETE FROM gratia.data_products WHERE id=$1", dp.ID) })
		return dp
	}
	claims := add("claims_reserve_register-d8e897b5")
	dup1 := add("duplicate_product-11111111")
	dup2 := add("duplicate_product-22222222")
	unbound := add("commercial_insurance_policy-28a6b4b7")
	deps := CatalogToolDeps{Queries: q, DataProductIDs: []uuid.UUID{claims.ID, dup1.ID, dup2.ID}}

	for _, tc := range []struct {
		input string
		want  uuid.UUID
		errs  []string
	}{
		{input: claims.ID.String(), want: claims.ID},
		{input: claims.Name, want: claims.ID},
		{input: "CLAIMS_RESERVE_REGISTER-D8E897B5", want: claims.ID},
		{input: "claims_reserve_register", want: claims.ID},
		{input: "Claims-Reserve Register", want: claims.ID},
		{input: "claims reserve register d8e897b5", want: claims.ID},
		{input: dup1.Name, want: dup1.ID},
		{input: "duplicate product", errs: []string{"ambiguous", dup1.Name, dup2.Name}},
		{input: "unknown", errs: []string{"not bound or not found", claims.Name}},
		{input: "claims", errs: []string{"not bound or not found"}},
		{input: "claims_reserve_register-deadbeef", errs: []string{"not bound or not found"}},
		{input: "", errs: []string{"not bound or not found"}},
		{input: "---", errs: []string{"not bound or not found"}},
		{input: "commercial_insurance_policy", errs: []string{"not bound or not found"}},
		{input: unbound.Name, errs: []string{"not bound or not found"}},
		{input: unbound.ID.String(), errs: []string{"not bound or not found"}},
	} {
		got, err := resolveBoundDP(ctx, deps, tc.input)
		if len(tc.errs) == 0 {
			if err != nil || got.ID != tc.want {
				t.Errorf("%q: got %q, err %v; want %s", tc.input, got.Name, err, tc.want)
			}
			continue
		}
		if err == nil {
			t.Errorf("%q: unexpectedly resolved to %q", tc.input, got.Name)
			continue
		}
		for _, e := range tc.errs {
			if !strings.Contains(err.Error(), e) {
				t.Errorf("%q: error %q missing %q", tc.input, err, e)
			}
		}
		_, listed, _ := strings.Cut(err.Error(), "exact names: ")
		if strings.Contains(listed, unbound.Name) {
			t.Errorf("%q: error exposes unbound data product: %v", tc.input, err)
		}
	}

	restricted := auth.ContextWithAllowedDPIDs(ctx, []uuid.UUID{claims.ID})
	if _, err := resolveBoundDP(restricted, deps, "unknown"); err == nil || strings.Contains(err.Error(), dup1.Name) || !strings.Contains(err.Error(), claims.Name) {
		t.Errorf("restricted error=%v", err)
	}

	list := RecordTools(CatalogToolDeps{Queries: q, DataProductIDs: deps.DataProductIDs, AllowRecordWrite: true})
	call := func(tool agents.Tool, dp string) (string, error) {
		args, _ := json.Marshal(map[string]any{"data_product": dp, "id": "x", "values": map[string]any{}})
		return tool.Run(ctx, args)
	}
	for _, tool := range list {
		if _, err := call(tool, "commercial_insurance_policy"); err == nil || !strings.Contains(err.Error(), "not bound or not found") {
			t.Errorf("%s must not resolve unbound data product: %v", tool.Name, err)
		}
	}

	tool := withDPResolution(agents.Tool{Run: func(ctx context.Context, args json.RawMessage) (string, error) {
		_, err := resolveBoundDP(ctx, deps, string(args))
		return "{\"found\":false}", err
	}})
	out, err := tool.Run(ctx, json.RawMessage("claims_reserve_register"))
	if err != nil || out != "{\"name_resolution\":{\"requested\":\"claims_reserve_register\",\"resolved\":\"claims_reserve_register-d8e897b5\"},\"found\":false}" {
		t.Errorf("annotated result=%s err=%v", out, err)
	}
	out, err = tool.Run(ctx, json.RawMessage(claims.Name))
	if err != nil || out != "{\"found\":false}" {
		t.Errorf("exact result=%s err=%v", out, err)
	}
	for _, tl := range list {
		if out, err := call(tl, "claims_reserve_register"); err == nil || !strings.Contains(err.Error(), "resolved to \"claims_reserve_register-d8e897b5\"") {
			t.Errorf("%s must annotate resolution: out=%s err=%v", tl.Name, out, err)
		}
	}

	if _, err := call(toolByName(t, RecordTools(CatalogToolDeps{Queries: q, DataProductIDs: deps.DataProductIDs, WritableDataProductIDs: map[uuid.UUID]bool{dup1.ID: true}}), "delete_record"), "claims_reserve_register"); err == nil || !strings.Contains(err.Error(), "write access denied") {
		t.Errorf("tolerant resolution must preserve write permissions: %v", err)
	}

	many := CatalogToolDeps{Queries: q, DataProductIDs: []uuid.UUID{claims.ID}}
	for i := 0; i < 21; i++ {
		many.DataProductIDs = append(many.DataProductIDs, add(fmt.Sprintf("many_%s_%02d", suffix, i)).ID)
	}
	_, err = resolveBoundDP(ctx, many, "unknown")
	if err == nil {
		t.Fatal("unknown data product must fail")
	}
	_, listed, _ := strings.Cut(err.Error(), "exact names: ")
	if n := len(strings.Split(strings.TrimSuffix(listed, ", ..."), ", ")); n != 20 {
		t.Errorf("listed %d names, want 20: %v", n, err)
	}
}
