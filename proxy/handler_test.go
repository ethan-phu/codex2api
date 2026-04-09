package proxy

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/codex2api/auth"
	"github.com/codex2api/cache"
	"github.com/codex2api/database"
	"github.com/gin-gonic/gin"
)

func TestSendFinalUpstreamError_UsageLimitRewrites429(t *testing.T) {
	gin.SetMode(gin.TestMode)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)

	handler := &Handler{}
	body := []byte(`{"error":{"type":"usage_limit_reached","message":"The usage limit has been reached","plan_type":"free","resets_at":1775317531,"resets_in_seconds":602705}}`)

	handler.sendFinalUpstreamError(ctx, http.StatusTooManyRequests, body)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusServiceUnavailable)
	}
	if got := recorder.Header().Get("Retry-After"); got != "602705" {
		t.Fatalf("Retry-After = %q, want %q", got, "602705")
	}

	var payload struct {
		Error struct {
			Message         string `json:"message"`
			Type            string `json:"type"`
			Code            string `json:"code"`
			PlanType        string `json:"plan_type"`
			ResetsAt        int64  `json:"resets_at"`
			ResetsInSeconds int64  `json:"resets_in_seconds"`
		} `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.Error.Type != "server_error" {
		t.Fatalf("type = %q, want %q", payload.Error.Type, "server_error")
	}
	if payload.Error.Code != "account_pool_usage_limit_reached" {
		t.Fatalf("code = %q, want %q", payload.Error.Code, "account_pool_usage_limit_reached")
	}
	if payload.Error.PlanType != "free" {
		t.Fatalf("plan_type = %q, want %q", payload.Error.PlanType, "free")
	}
	if payload.Error.ResetsAt != 1775317531 {
		t.Fatalf("resets_at = %d, want %d", payload.Error.ResetsAt, 1775317531)
	}
	if payload.Error.ResetsInSeconds != 602705 {
		t.Fatalf("resets_in_seconds = %d, want %d", payload.Error.ResetsInSeconds, 602705)
	}
	if payload.Error.Message == "" {
		t.Fatal("expected non-empty aggregated error message")
	}
}

func TestSendFinalUpstreamError_FallsBackForNonUsageLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)

	handler := &Handler{}
	body := []byte(`{"error":{"type":"rate_limit_error","message":"Too many requests"}}`)

	handler.sendFinalUpstreamError(ctx, http.StatusTooManyRequests, body)

	if recorder.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusTooManyRequests)
	}
	if got := recorder.Header().Get("Retry-After"); got != "" {
		t.Fatalf("Retry-After = %q, want empty", got)
	}
}

func TestSendFinalUpstreamError_UsageLimitMissingTimeFields(t *testing.T) {
	gin.SetMode(gin.TestMode)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)

	handler := &Handler{}
	// usage_limit_reached 但不含 resets_at / resets_in_seconds
	body := []byte(`{"error":{"type":"usage_limit_reached","message":"limit reached"}}`)

	handler.sendFinalUpstreamError(ctx, http.StatusTooManyRequests, body)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusServiceUnavailable)
	}
	// 无 resets_in_seconds 时不应设置 Retry-After
	if got := recorder.Header().Get("Retry-After"); got != "" {
		t.Fatalf("Retry-After = %q, want empty (no resets_in_seconds)", got)
	}

	// 验证零值字段不出现在响应中
	var raw map[string]map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode: %v", err)
	}
	errObj := raw["error"]
	if _, exists := errObj["resets_at"]; exists {
		t.Fatal("resets_at should be omitted when 0")
	}
	if _, exists := errObj["resets_in_seconds"]; exists {
		t.Fatal("resets_in_seconds should be omitted when 0")
	}
	if _, exists := errObj["plan_type"]; exists {
		t.Fatal("plan_type should be omitted when empty")
	}
}

func TestSendFinalUpstreamError_Non429StatusPassthrough(t *testing.T) {
	gin.SetMode(gin.TestMode)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)

	handler := &Handler{}
	body := []byte(`{"error":{"type":"server_error","message":"internal failure"}}`)

	handler.sendFinalUpstreamError(ctx, http.StatusInternalServerError, body)

	// 非 429 直接透传原状态码
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusInternalServerError)
	}
}

func TestAuthMiddlewareSetsAPIKeyContext(t *testing.T) {
	gin.SetMode(gin.TestMode)

	dbPath := filepath.Join(t.TempDir(), "codex2api.db")
	db, err := database.New("sqlite", dbPath)
	if err != nil {
		t.Fatalf("database.New 返回错误: %v", err)
	}
	defer db.Close()

	key := "sk-test-auth-1234567890"
	id, err := db.InsertAPIKey(context.Background(), "Team A", key)
	if err != nil {
		t.Fatalf("InsertAPIKey 返回错误: %v", err)
	}

	handler := NewHandler(nil, db, nil, nil)
	router := gin.New()
	router.Use(handler.authMiddleware())
	router.GET("/ok", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"id":     c.MustGet(contextAPIKeyID),
			"name":   c.MustGet(contextAPIKeyName),
			"masked": c.MustGet(contextAPIKeyMasked),
			"raw":    c.MustGet("apiKey"),
		})
	})

	req := httptest.NewRequest(http.MethodGet, "/ok", nil)
	req.Header.Set("Authorization", "Bearer "+key)
	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	var payload struct {
		ID     int64  `json:"id"`
		Name   string `json:"name"`
		Masked string `json:"masked"`
		Raw    string `json:"raw"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("json.Unmarshal 返回错误: %v", err)
	}

	if payload.ID != id {
		t.Fatalf("id = %d, want %d", payload.ID, id)
	}
	if payload.Name != "Team A" {
		t.Fatalf("name = %q, want %q", payload.Name, "Team A")
	}
	if payload.Masked == "" || payload.Masked == key {
		t.Fatalf("masked = %q, want masked value", payload.Masked)
	}
	if payload.Raw != key {
		t.Fatalf("raw = %q, want %q", payload.Raw, key)
	}
}

func TestChatCompletionsRetryStaysOnInitiallySelectedAccountType(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := auth.NewStore(nil, cache.NewMemory(1), &database.SystemSettings{
		MaxConcurrency:  2,
		TestConcurrency: 1,
		TestModel:       "gpt-5.4",
	})
	store.AddAccount(&auth.Account{
		DBID:         1,
		Type:         "api_key",
		AccessToken:  "sk-a",
		ExpiresAt:    time.Now().Add(time.Hour),
		Status:       auth.StatusReady,
		Capabilities: auth.AccountCapabilities{ChatCompletions: true},
		ModelMapping: map[string]string{"gpt-5.4": "qwen3.5"},
	})
	store.AddAccount(&auth.Account{
		DBID:        2,
		Type:        "oauth",
		AccessToken: "at-b",
		ExpiresAt:   time.Now().Add(time.Hour),
		Status:      auth.StatusReady,
	})

	h := NewHandler(store, nil, nil, nil)
	attempt := 0
	orig := APIKeyExecuteFunc
	defer func() { APIKeyExecuteFunc = orig }()
	APIKeyExecuteFunc = func(ctx context.Context, account *auth.Account, requestBody []byte, capability RequestCapability, proxyOverride string, headers http.Header) (*http.Response, error) {
		attempt++
		if account.Type != "api_key" {
			t.Fatalf("retry switched to %s, want api_key", account.Type)
		}
		if attempt == 1 {
			return nil, ErrUpstream(http.StatusTooManyRequests, "rate limited", nil)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"id":"ok","object":"response","output":[]}`)), Header: make(http.Header)}, nil
	}

	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"gpt-5.4","messages":[{"role":"user","content":"hi"}]}`))
	ctx.Request.Header.Set("Content-Type", "application/json")

	h.ChatCompletions(ctx)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d when no alternative api_key account exists", rec.Code, http.StatusServiceUnavailable)
	}
	if attempt != 1 {
		t.Fatalf("attempts = %d, want 1; handler should not fall back to oauth after api_key is locked", attempt)
	}
	if attempt == 0 {
		t.Fatal("expected api_key executor to be called")
	}
}

func TestResponsesRetryStaysOnInitiallySelectedAccountType(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := auth.NewStore(nil, cache.NewMemory(1), &database.SystemSettings{
		MaxConcurrency:  2,
		TestConcurrency: 1,
		TestModel:       "gpt-5.4",
	})
	store.AddAccount(&auth.Account{
		DBID:         1,
		Type:         "api_key",
		AccessToken:  "sk-a",
		ExpiresAt:    time.Now().Add(time.Hour),
		Status:       auth.StatusReady,
		Capabilities: auth.AccountCapabilities{ChatCompletions: true},
		ModelMapping: map[string]string{"gpt-5.4": "qwen3.5"},
	})
	store.AddAccount(&auth.Account{
		DBID:        2,
		Type:        "oauth",
		AccessToken: "at-b",
		ExpiresAt:   time.Now().Add(time.Hour),
		Status:      auth.StatusReady,
	})

	h := NewHandler(store, nil, nil, nil)
	attempt := 0
	orig := APIKeyExecuteFunc
	defer func() { APIKeyExecuteFunc = orig }()
	APIKeyExecuteFunc = func(ctx context.Context, account *auth.Account, requestBody []byte, capability RequestCapability, proxyOverride string, headers http.Header) (*http.Response, error) {
		attempt++
		if account.Type != "api_key" {
			t.Fatalf("retry switched to %s, want api_key", account.Type)
		}
		if attempt == 1 {
			return nil, ErrUpstream(http.StatusTooManyRequests, "rate limited", nil)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"id":"ok","object":"response","output":[]}`)), Header: make(http.Header)}, nil
	}

	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"gpt-5.4","input":"hi"}`))
	ctx.Request.Header.Set("Content-Type", "application/json")

	h.Responses(ctx)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d when no alternative api_key account exists", rec.Code, http.StatusServiceUnavailable)
	}
	if attempt != 1 {
		t.Fatalf("attempts = %d, want 1; handler should not fall back to oauth after api_key is locked", attempt)
	}
}

func TestMessagesRetryStaysOnInitiallySelectedAccountType(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := auth.NewStore(nil, cache.NewMemory(1), &database.SystemSettings{
		MaxConcurrency:  2,
		TestConcurrency: 1,
		TestModel:       "gpt-5.4",
	})
	store.AddAccount(&auth.Account{
		DBID:         1,
		Type:         "api_key",
		AccessToken:  "sk-a",
		ExpiresAt:    time.Now().Add(time.Hour),
		Status:       auth.StatusReady,
		Capabilities: auth.AccountCapabilities{ChatCompletions: true},
		ModelMapping: map[string]string{"gpt-5.4": "qwen3.5"},
	})
	store.AddAccount(&auth.Account{
		DBID:        2,
		Type:        "oauth",
		AccessToken: "at-b",
		ExpiresAt:   time.Now().Add(time.Hour),
		Status:      auth.StatusReady,
	})

	h := NewHandler(store, nil, nil, nil)
	attempt := 0
	orig := APIKeyExecuteFunc
	defer func() { APIKeyExecuteFunc = orig }()
	APIKeyExecuteFunc = func(ctx context.Context, account *auth.Account, requestBody []byte, capability RequestCapability, proxyOverride string, headers http.Header) (*http.Response, error) {
		attempt++
		if account.Type != "api_key" {
			t.Fatalf("retry switched to %s, want api_key", account.Type)
		}
		if attempt == 1 {
			return nil, ErrUpstream(http.StatusTooManyRequests, "rate limited", nil)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"id":"ok","object":"response","output":[]}`)), Header: make(http.Header)}, nil
	}

	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(`{"model":"claude-3-5-sonnet-20241022","max_tokens":64,"messages":[{"role":"user","content":"hi"}]}`))
	ctx.Request.Header.Set("Content-Type", "application/json")

	h.Messages(ctx)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d when no alternative api_key account exists", rec.Code, http.StatusServiceUnavailable)
	}
	if attempt != 1 {
		t.Fatalf("attempts = %d, want 1; handler should not fall back to oauth after api_key is locked", attempt)
	}
}

func TestChatCompletionsUsesRawChatBodyForAPIKeyExecutor(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := auth.NewStore(nil, cache.NewMemory(1), &database.SystemSettings{MaxConcurrency: 1, TestConcurrency: 1, TestModel: "gpt-5.4"})
	store.AddAccount(&auth.Account{
		DBID:         1,
		Type:         "api_key",
		AccessToken:  "sk-a",
		ExpiresAt:    time.Now().Add(time.Hour),
		Status:       auth.StatusReady,
		Capabilities: auth.AccountCapabilities{ChatCompletions: true},
		ModelMapping: map[string]string{"gpt-5.4": "qwen3.5"},
	})

	h := NewHandler(store, nil, nil, nil)
	var gotCapability RequestCapability
	var gotBody string
	orig := APIKeyExecuteFunc
	defer func() { APIKeyExecuteFunc = orig }()
	APIKeyExecuteFunc = func(ctx context.Context, account *auth.Account, requestBody []byte, capability RequestCapability, proxyOverride string, headers http.Header) (*http.Response, error) {
		gotCapability = capability
		gotBody = string(requestBody)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"id":"ok","object":"chat.completion","choices":[]}`)), Header: make(http.Header)}, nil
	}

	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"gpt-5.4","messages":[{"role":"user","content":"hi"}]}`))
	ctx.Request.Header.Set("Content-Type", "application/json")

	h.ChatCompletions(ctx)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if gotCapability != RequestCapabilityChatCompletions {
		t.Fatalf("capability = %q, want %q", gotCapability, RequestCapabilityChatCompletions)
	}
	if !strings.Contains(gotBody, `"messages"`) {
		t.Fatalf("body = %s, want raw chat body", gotBody)
	}
	if strings.Contains(gotBody, `"input"`) {
		t.Fatalf("body = %s, should not contain codex input field", gotBody)
	}
}

func TestResponsesUsesRawResponsesBodyForAPIKeyExecutor(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := auth.NewStore(nil, cache.NewMemory(1), &database.SystemSettings{MaxConcurrency: 1, TestConcurrency: 1, TestModel: "gpt-5.4"})
	store.AddAccount(&auth.Account{
		DBID:         1,
		Type:         "api_key",
		AccessToken:  "sk-a",
		ExpiresAt:    time.Now().Add(time.Hour),
		Status:       auth.StatusReady,
		Capabilities: auth.AccountCapabilities{Responses: true},
		ModelMapping: map[string]string{"gpt-5.4": "qwen3.5"},
	})

	h := NewHandler(store, nil, nil, nil)
	var gotCapability RequestCapability
	var gotBody string
	orig := APIKeyExecuteFunc
	defer func() { APIKeyExecuteFunc = orig }()
	APIKeyExecuteFunc = func(ctx context.Context, account *auth.Account, requestBody []byte, capability RequestCapability, proxyOverride string, headers http.Header) (*http.Response, error) {
		gotCapability = capability
		gotBody = string(requestBody)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"id":"ok","object":"response","output":[]}`)), Header: make(http.Header)}, nil
	}

	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"gpt-5.4","input":"hi"}`))
	ctx.Request.Header.Set("Content-Type", "application/json")

	h.Responses(ctx)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if gotCapability != RequestCapabilityResponses {
		t.Fatalf("capability = %q, want %q", gotCapability, RequestCapabilityResponses)
	}
	if !strings.Contains(gotBody, `"input":"hi"`) {
		t.Fatalf("body = %s, want raw responses body", gotBody)
	}
}

func TestChatCompletionsStreamsRawOpenAIChunksForAPIKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := auth.NewStore(nil, cache.NewMemory(1), &database.SystemSettings{MaxConcurrency: 1, TestConcurrency: 1, TestModel: "gpt-5.4"})
	store.AddAccount(&auth.Account{
		DBID:         1,
		Type:         "api_key",
		AccessToken:  "sk-a",
		ExpiresAt:    time.Now().Add(time.Hour),
		Status:       auth.StatusReady,
		Capabilities: auth.AccountCapabilities{ChatCompletions: true},
		ModelMapping: map[string]string{"gpt-5.4": "gpt-5.4"},
	})

	h := NewHandler(store, nil, nil, nil)
	orig := APIKeyExecuteFunc
	defer func() { APIKeyExecuteFunc = orig }()
	APIKeyExecuteFunc = func(ctx context.Context, account *auth.Account, requestBody []byte, capability RequestCapability, proxyOverride string, headers http.Header) (*http.Response, error) {
		body := "data: {\"id\":\"x\",\"object\":\"chat.completion.chunk\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"hello\"},\"finish_reason\":null}]}\n\n" +
			"data: [DONE]\n\n"
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	}

	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"gpt-5.4","messages":[{"role":"user","content":"hi"}],"stream":true}`))
	ctx.Request.Header.Set("Content-Type", "application/json")

	h.ChatCompletions(ctx)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), `chat.completion.chunk`) {
		t.Fatalf("body = %s, want raw openai chunk passthrough", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `[DONE]`) {
		t.Fatalf("body = %s, want [DONE] marker", rec.Body.String())
	}
}
