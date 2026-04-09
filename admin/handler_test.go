package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/codex2api/auth"
	"github.com/codex2api/cache"
	"github.com/codex2api/database"
	"github.com/codex2api/proxy"
	"github.com/gin-gonic/gin"
)

func TestRefreshAccountRejectsInvalidID(t *testing.T) {
	gin.SetMode(gin.TestMode)

	handler := &Handler{
		refreshAccount: func(context.Context, int64) error {
			t.Fatal("refresh should not be called for invalid id")
			return nil
		},
	}

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Params = gin.Params{{Key: "id", Value: "bad-id"}}
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/admin/accounts/bad-id/refresh", nil)

	handler.RefreshAccount(ctx)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}

	var payload map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got := payload["error"]; got != "无效的账号 ID" {
		t.Fatalf("error = %q, want %q", got, "无效的账号 ID")
	}
}

func TestRefreshAccountRunsSingleRefresh(t *testing.T) {
	gin.SetMode(gin.TestMode)

	var called bool
	var gotID int64
	handler := &Handler{
		refreshAccount: func(_ context.Context, id int64) error {
			called = true
			gotID = id
			return nil
		},
	}

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Params = gin.Params{{Key: "id", Value: "42"}}
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/admin/accounts/42/refresh", nil)

	handler.RefreshAccount(ctx)

	if !called {
		t.Fatal("expected refresh to be called")
	}
	if gotID != 42 {
		t.Fatalf("refresh id = %d, want %d", gotID, 42)
	}
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	var payload map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got := payload["message"]; got != "账号刷新成功" {
		t.Fatalf("message = %q, want %q", got, "账号刷新成功")
	}
}

func TestRefreshAccountReturnsNotFoundForMissingAccount(t *testing.T) {
	gin.SetMode(gin.TestMode)

	handler := &Handler{
		refreshAccount: func(context.Context, int64) error {
			return errors.New("账号 7 不存在")
		},
	}

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Params = gin.Params{{Key: "id", Value: "7"}}
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/admin/accounts/7/refresh", nil)

	handler.RefreshAccount(ctx)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNotFound)
	}

	var payload map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got := payload["error"]; got != "账号 7 不存在" {
		t.Fatalf("error = %q, want %q", got, "账号 7 不存在")
	}
}

func TestRefreshAccountReturnsRefreshFailure(t *testing.T) {
	gin.SetMode(gin.TestMode)

	handler := &Handler{
		refreshAccount: func(context.Context, int64) error {
			return errors.New("upstream unavailable")
		},
	}

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Params = gin.Params{{Key: "id", Value: "9"}}
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/admin/accounts/9/refresh", nil)

	handler.RefreshAccount(ctx)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusInternalServerError)
	}

	var payload map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got := payload["error"]; got != "刷新失败: upstream unavailable" {
		t.Fatalf("error = %q, want %q", got, "刷新失败: upstream unavailable")
	}
}

func TestGetUsageLogsRejectsInvalidAPIKeyID(t *testing.T) {
	gin.SetMode(gin.TestMode)

	handler := &Handler{}
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/admin/usage/logs?start=2026-01-01T00:00:00Z&end=2026-01-02T00:00:00Z&page=1&api_key_id=bad", nil)

	handler.GetUsageLogs(ctx)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}

	var payload map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got := payload["error"]; got != "api_key_id 参数无效，需要正整数" {
		t.Fatalf("error = %q, want %q", got, "api_key_id 参数无效，需要正整数")
	}
}

func TestAddAPIKeyAccountRejectsMissingBaseURLAndCapabilities(t *testing.T) {
	gin.SetMode(gin.TestMode)

	handler := &Handler{}
	body := `{
		"name":"provider-a",
		"type":"api_key",
		"access_token":"sk-test",
		"base_url":"",
		"capabilities":{},
		"model_mapping":{"gpt-5.4":"qwen3.5"}
	}`

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/admin/accounts", strings.NewReader(body))
	ctx.Request.Header.Set("Content-Type", "application/json")

	handler.AddAccount(ctx)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}

	var payload map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got := payload["error"]; got != "base_url 是必填字段" {
		t.Fatalf("error = %q, want %q", got, "base_url 是必填字段")
	}
}

func TestAddAccountCreatesAPIKeyAccount(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dbPath := filepath.Join(t.TempDir(), "codex2api.db")
	db, err := database.New("sqlite", dbPath)
	if err != nil {
		t.Fatalf("database.New(sqlite) error = %v", err)
	}
	defer db.Close()

	store := auth.NewStore(db, cache.NewMemory(1), &database.SystemSettings{
		MaxConcurrency:  2,
		TestConcurrency: 1,
		TestModel:       "gpt-5.4",
	})
	handler := NewHandler(store, db, cache.NewMemory(1), nil, "")

	body := `{
		"name":"provider-a",
		"type":"api_key",
		"access_token":"sk-test",
		"base_url":"https://provider.example.com/v1",
		"capabilities":{"chat_completions":true,"responses":false},
		"model_mapping":{"gpt-5.4":"qwen3.5"},
		"allow_unmapped_model_passthrough":false
	}`

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/admin/accounts", strings.NewReader(body))
	ctx.Request.Header.Set("Content-Type", "application/json")

	handler.AddAccount(ctx)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}

	var payload createAccountResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.ID == 0 {
		t.Fatal("expected created account id")
	}

	acc := store.FindByID(payload.ID)
	if acc == nil {
		t.Fatal("expected api_key account added to runtime store")
	}
	if acc.Type != "api_key" {
		t.Fatalf("Type = %q, want api_key", acc.Type)
	}
	if acc.BaseURL != "https://provider.example.com/v1" {
		t.Fatalf("BaseURL = %q, want provider url", acc.BaseURL)
	}
	if got := acc.ModelMapping["gpt-5.4"]; got != "qwen3.5" {
		t.Fatalf("ModelMapping[gpt-5.4] = %q, want qwen3.5", got)
	}

	rows, err := db.ListActive(context.Background())
	if err != nil {
		t.Fatalf("ListActive() error = %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("active accounts = %d, want 1", len(rows))
	}
	if rows[0].Type != "api_key" {
		t.Fatalf("stored type = %q, want api_key", rows[0].Type)
	}
	if rows[0].GetCredential("base_url") != "https://provider.example.com/v1" {
		t.Fatalf("stored base_url = %q, want provider url", rows[0].GetCredential("base_url"))
	}
}

func TestListAccountsIncludesAPIKeyTypeAndBaseURL(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dbPath := filepath.Join(t.TempDir(), "codex2api.db")
	db, err := database.New("sqlite", dbPath)
	if err != nil {
		t.Fatalf("database.New(sqlite) error = %v", err)
	}
	defer db.Close()

	store := auth.NewStore(db, cache.NewMemory(1), &database.SystemSettings{
		MaxConcurrency:  2,
		TestConcurrency: 1,
		TestModel:       "gpt-5.4",
	})
	handler := NewHandler(store, db, cache.NewMemory(1), nil, "")

	id, err := db.InsertAccountWithTypeAndCredentials(context.Background(), "provider-a", "api_key", map[string]interface{}{
		"access_token": "sk-test",
		"base_url":     "https://provider.example.com/v1",
	}, "")
	if err != nil {
		t.Fatalf("InsertAccountWithTypeAndCredentials() error = %v", err)
	}
	store.AddAccount(&auth.Account{DBID: id, Type: "api_key", AccessToken: "sk-test", BaseURL: "https://provider.example.com/v1"})

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/admin/accounts", nil)

	handler.ListAccounts(ctx)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}

	var payload accountsResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(payload.Accounts) != 1 {
		t.Fatalf("len(accounts) = %d, want 1", len(payload.Accounts))
	}
	if payload.Accounts[0].Type != "api_key" {
		t.Fatalf("Type = %q, want api_key", payload.Accounts[0].Type)
	}
	if payload.Accounts[0].BaseURL != "https://provider.example.com/v1" {
		t.Fatalf("BaseURL = %q, want provider URL", payload.Accounts[0].BaseURL)
	}
	if payload.Accounts[0].RecommendedPath != "/v1/responses" {
		t.Fatalf("RecommendedPath = %q, want /v1/responses", payload.Accounts[0].RecommendedPath)
	}
}

func TestTestConnectionStoresAPIKeyCapabilityProbe(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dbPath := filepath.Join(t.TempDir(), "codex2api.db")
	db, err := database.New("sqlite", dbPath)
	if err != nil {
		t.Fatalf("database.New(sqlite) error = %v", err)
	}
	defer db.Close()

	store := auth.NewStore(db, cache.NewMemory(1), &database.SystemSettings{
		MaxConcurrency:  2,
		TestConcurrency: 1,
		TestModel:       "gpt-5.4",
	})
	handler := NewHandler(store, db, cache.NewMemory(1), nil, "")

	id, err := db.InsertAccountWithTypeAndCredentials(context.Background(), "provider-a", "api_key", map[string]interface{}{
		"access_token": "sk-test",
		"base_url":     "https://provider.example.com/v1",
		"capabilities": map[string]interface{}{"chat_completions": false, "responses": false},
	}, "")
	if err != nil {
		t.Fatalf("InsertAccountWithTypeAndCredentials() error = %v", err)
	}
	store.AddAccount(&auth.Account{DBID: id, Type: "api_key", AccessToken: "sk-test", BaseURL: "https://provider.example.com/v1"})

	origProbe := proxy.APIKeyProbeFunc
	defer func() { proxy.APIKeyProbeFunc = origProbe }()
	probeCalled := false
	proxy.APIKeyProbeFunc = func(ctx context.Context, acc *auth.Account) (auth.AccountCapabilityProbe, error) {
		probeCalled = true
		return auth.AccountCapabilityProbe{
			ChatCompletions:  true,
			Responses:        false,
			ChatMessage:      "ok",
			ResponsesMessage: "404",
			ProbedAt:         time.Date(2026, 4, 9, 12, 0, 0, 0, time.UTC),
		}, nil
	}

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(id, 10)}}
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/admin/accounts/1/test", nil)

	handler.TestConnection(ctx)

	if !probeCalled {
		t.Fatal("expected APIKeyProbeFunc to be called")
	}
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}

	rows, err := db.ListActive(context.Background())
	if err != nil {
		t.Fatalf("ListActive() error = %v", err)
	}
	probe := database.MapObject(rows[0].Credentials, "capabilities_probe")
	if !database.MapBool(probe, "chat_completions") {
		t.Fatalf("chat_completions probe = false, want true")
	}
	if got := database.MapString(probe, "chat_message"); got != "ok" {
		t.Fatalf("chat_message = %q, want ok", got)
	}
}
