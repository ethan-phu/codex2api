package auth

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/codex2api/cache"
	"github.com/codex2api/database"
)

func TestLoadFromDBLoadsAPIKeyAccountConfig(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "codex2api.db")

	db, err := database.New("sqlite", dbPath)
	if err != nil {
		t.Fatalf("database.New(sqlite) error = %v", err)
	}
	defer db.Close()

	store := NewStore(db, cache.NewMemory(1), &database.SystemSettings{
		MaxConcurrency:  2,
		TestConcurrency: 1,
		TestModel:       "gpt-5.4",
	})

	id, err := db.InsertATAccount(ctx, "provider-a", "sk-test", "")
	if err != nil {
		t.Fatalf("InsertATAccount() error = %v", err)
	}

	if err := db.UpdateAccountType(ctx, id, "api_key"); err != nil {
		t.Fatalf("UpdateAccountType() error = %v", err)
	}

	if err := db.UpdateCredentials(ctx, id, map[string]interface{}{
		"base_url": "https://provider.example.com/v1",
		"capabilities": map[string]interface{}{
			"chat_completions": true,
			"responses":        false,
		},
		"capabilities_probe": map[string]interface{}{
			"chat_completions": true,
			"responses":        false,
			"chat_message":     "ok",
		},
		"model_mapping": map[string]interface{}{
			"gpt-5.4": "qwen3.5",
		},
		"allow_unmapped_model_passthrough": false,
	}); err != nil {
		t.Fatalf("UpdateCredentials() error = %v", err)
	}

	if err := store.loadFromDB(ctx); err != nil {
		t.Fatalf("loadFromDB() error = %v", err)
	}

	acc := store.FindByID(id)
	if acc == nil {
		t.Fatal("expected account loaded into store")
	}
	if acc.Type != "api_key" {
		t.Fatalf("Type = %q, want api_key", acc.Type)
	}
	if acc.BaseURL != "https://provider.example.com/v1" {
		t.Fatalf("BaseURL = %q, want provider URL", acc.BaseURL)
	}
	if !acc.Capabilities.ChatCompletions || acc.Capabilities.Responses {
		t.Fatalf("Capabilities = %+v, want chat only", acc.Capabilities)
	}
	if !acc.CapabilityProbe.ChatCompletions || acc.CapabilityProbe.Responses {
		t.Fatalf("CapabilityProbe = %+v, want chat only", acc.CapabilityProbe)
	}
	if got := acc.ModelMapping["gpt-5.4"]; got != "qwen3.5" {
		t.Fatalf("ModelMapping[gpt-5.4] = %q, want qwen3.5", got)
	}
	if acc.AllowUnmappedModelPassthrough {
		t.Fatal("AllowUnmappedModelPassthrough = true, want false")
	}
}

func TestNextExcludingFilteredFiltersAPIKeyByCapabilityAndModelMapping(t *testing.T) {
	store := NewStore(nil, cache.NewMemory(1), &database.SystemSettings{
		MaxConcurrency:  2,
		TestConcurrency: 1,
		TestModel:       "gpt-5.4",
	})
	store.accounts = []*Account{
		{
			DBID:         1,
			Type:         "api_key",
			AccessToken:  "sk-a",
			ExpiresAt:    time.Now().Add(time.Hour),
			Capabilities: AccountCapabilities{ChatCompletions: true},
			ModelMapping: map[string]string{"gpt-5.4": "qwen3.5"},
			Status:       StatusReady,
		},
		{
			DBID:         2,
			Type:         "api_key",
			AccessToken:  "sk-b",
			ExpiresAt:    time.Now().Add(time.Hour),
			Capabilities: AccountCapabilities{Responses: true},
			ModelMapping: map[string]string{"gpt-5.4": "qwen-plus"},
			Status:       StatusReady,
		},
	}

	acc := store.NextExcludingFiltered(nil, AccountSelectionFilter{
		RequestCapability: RequestCapabilityChatCompletions,
		Model:             "gpt-5.4",
	})
	if acc == nil {
		t.Fatal("expected account to be selected")
	}
	if acc.DBID != 1 {
		t.Fatalf("selected DBID = %d, want 1", acc.DBID)
	}
	store.Release(acc)
}

func TestNextExcludingFilteredHonorsLockedAccountType(t *testing.T) {
	store := NewStore(nil, cache.NewMemory(1), &database.SystemSettings{
		MaxConcurrency:  2,
		TestConcurrency: 1,
		TestModel:       "gpt-5.4",
	})
	store.accounts = []*Account{
		{DBID: 1, Type: "api_key", AccessToken: "sk-a", ExpiresAt: time.Now().Add(time.Hour), Status: StatusReady},
		{DBID: 2, Type: "oauth", AccessToken: "at-b", ExpiresAt: time.Now().Add(time.Hour), Status: StatusReady},
	}

	acc := store.NextExcludingFiltered(nil, AccountSelectionFilter{LockedAccountType: "oauth"})
	if acc == nil {
		t.Fatal("expected account to be selected")
	}
	if acc.DBID != 2 {
		t.Fatalf("selected DBID = %d, want 2", acc.DBID)
	}
	store.Release(acc)
}

func TestNextExcludingFilteredSkipsAPIKeyWithoutMappingWhenPassthroughDisabled(t *testing.T) {
	store := NewStore(nil, cache.NewMemory(1), &database.SystemSettings{
		MaxConcurrency:  2,
		TestConcurrency: 1,
		TestModel:       "gpt-5.4",
	})
	store.accounts = []*Account{
		{
			DBID:         1,
			Type:         "api_key",
			AccessToken:  "sk-a",
			ExpiresAt:    time.Now().Add(time.Hour),
			Capabilities: AccountCapabilities{ChatCompletions: true},
			ModelMapping: map[string]string{"gpt-4.1": "qwen3.5"},
			Status:       StatusReady,
		},
	}

	acc := store.NextExcludingFiltered(nil, AccountSelectionFilter{
		RequestCapability: RequestCapabilityChatCompletions,
		Model:             "gpt-5.4",
	})
	if acc != nil {
		t.Fatalf("selected DBID = %d, want nil", acc.DBID)
	}
}

func TestNextExcludingFilteredKeepsSelectingLockedAccountTypeAcrossRetries(t *testing.T) {
	store := NewStore(nil, cache.NewMemory(1), &database.SystemSettings{
		MaxConcurrency:  2,
		TestConcurrency: 1,
		TestModel:       "gpt-5.4",
	})
	store.accounts = []*Account{
		{
			DBID:         1,
			Type:         "api_key",
			AccessToken:  "sk-a",
			ExpiresAt:    time.Now().Add(time.Hour),
			Capabilities: AccountCapabilities{ChatCompletions: true},
			ModelMapping: map[string]string{"gpt-5.4": "qwen3.5"},
			Status:       StatusReady,
		},
		{
			DBID:        2,
			Type:        "oauth",
			AccessToken: "at-b",
			ExpiresAt:   time.Now().Add(time.Hour),
			Status:      StatusReady,
		},
	}

	first := store.NextExcludingFiltered(nil, AccountSelectionFilter{
		RequestCapability: RequestCapabilityChatCompletions,
		Model:             "gpt-5.4",
	})
	if first == nil || first.Type != "api_key" {
		t.Fatalf("first selection = %+v, want api_key", first)
	}
	store.Release(first)

	second := store.NextExcludingFiltered(map[int64]bool{first.DBID: true}, AccountSelectionFilter{
		RequestCapability: RequestCapabilityChatCompletions,
		Model:             "gpt-5.4",
		LockedAccountType: "api_key",
	})
	if second != nil {
		t.Fatalf("second selection = %+v, want nil because no alternative api_key account", second)
	}
}
