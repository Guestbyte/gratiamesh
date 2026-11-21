package handlers

import (
	"testing"
)

func TestSetupProviderConfig_azure(t *testing.T) {
	cfg := setupProviderConfig(setupBaseModelRequest{
		ProviderKind:  "azure",
		ModelName:     "gpt-4o-dep",
		AzureEndpoint: "https://ex.openai.azure.com/",
	})
	if cfg == nil {
		t.Fatal("expected config")
	}
	if cfg["base_url"] != "https://ex.openai.azure.com/" {
		// endpoint is trimmed by handler before call; helper keeps as passed
		t.Fatalf("base_url=%v", cfg["base_url"])
	}
	deps, ok := cfg["azure_deployments"].(map[string]string)
	if !ok || deps["gpt-4o-dep"] != "gpt-4o-dep" {
		t.Fatalf("deployments=%v", cfg["azure_deployments"])
	}
}

func TestSetupProviderConfig_nonAzure(t *testing.T) {
	if setupProviderConfig(setupBaseModelRequest{ProviderKind: "openai"}) != nil {
		t.Fatal("expected nil")
	}
}
