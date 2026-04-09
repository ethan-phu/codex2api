# OpenAI API Key Upstream Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在不破坏现有 OAuth/auth 上游链路的前提下，为系统新增 `api_key` 类型账号、账号级 BaseURL、能力配置、模型映射和执行层分流，使 OpenAI 风格与 Anthropic 风格下游请求都能复用现有翻译与调度骨架，最终转发到 OpenAI-compatible 上游。

**Architecture:** 继续复用 `auth.Store` 的账号加载、调度、健康度、并发、冷却和重试骨架，只在“候选过滤”和“执行分流”两个位置增加能力。`oauth` 账号继续走现有 auth/Codex 链路；`api_key` 账号新增 OpenAI-compatible 执行器，并在执行前应用账号级接口能力和模型映射。管理后台负责 `api_key` 账号创建、编辑、探测和能力配置，但不覆盖用户手动配置。

**Tech Stack:** Go 1.23, Gin, PostgreSQL/SQLite, 现有 auth/proxy/admin/database 模块

---

## File Structure

**Modify:** `auth/store.go`
用途：扩展运行时账号模型、从数据库加载 `type/base_url/capabilities/model_mapping`，并在调度和重试时支持请求过滤与同类型重试。

**Create:** `auth/account_config.go`
用途：定义 `api_key` 账号运行时配置结构，例如能力配置、探测结果、模型映射、未映射透传开关；放置解析 `credentials` 的辅助函数，避免继续把 `store.go` 膨胀得更大。

**Create:** `auth/account_filter.go`
用途：定义请求能力类型、账号候选过滤器、同类型重试约束输入结构。该文件只做筛选与可执行性判断，不做调度排序。

**Modify:** `database/postgres.go`
用途：复用现有 `AccountRow.Type` 和 `credentials` 读写逻辑，补充读取布尔/对象类 credentials 的 helper，避免上层自己处理原始 `map[string]interface{}`。

**Modify:** `database/sqlite.go`
用途：与 PostgreSQL 一致，保证 SQLite 路径下的账号 `type/credentials` 读取能力对齐。

**Modify:** `admin/handler.go`
用途：新增或扩展 `api_key` 账号创建/编辑入口、列表展示字段、探测调用入口，并把能力配置和模型映射写入 `credentials`。

**Modify:** `admin/responses.go`
用途：扩展账号响应结构，加入 `type`、`base_url` 摘要、能力配置、探测结果、模型映射状态与未映射透传开关。

**Modify:** `admin/test_connection.go`
用途：把账号测试按 `type` 分流：`oauth` 继续走当前最小 Responses 探测；`api_key` 走 OpenAI-compatible 能力探测，并把建议值回填到 `capabilities_probe`。

**Create:** `admin/account_apikey.go`
用途：把 `api_key` 账号请求结构、脱敏展示、探测辅助、能力配置写入逻辑从 `handler.go` 中拆出，减少主 handler 文件继续增长。

**Modify:** `proxy/executor.go`
用途：在现有 `ExecuteRequest` 入口增加按账号 `type` 分流。`oauth` 保持原行为；`api_key` 调用新执行器。

**Create:** `proxy/executor_apikey.go`
用途：实现 OpenAI-compatible `api_key` 执行器，负责 BaseURL 规范化、接口路径选择、账号级模型映射、Authorization 头注入、流式与非流式透传。

**Create:** `proxy/request_capability.go`
用途：定义 `chat_completions`、`responses` 等请求能力类型，以及从 OpenAI/Anthropic 下游链路提取该能力的 helper。

**Create:** `proxy/model_mapping.go`
用途：实现 `api_key` 账号级模型映射应用逻辑，包括“存在映射”“允许未映射透传”“不可执行时报错”三种分支。

**Modify:** `proxy/handler.go`
用途：在 OpenAI 下游入口构造请求能力类型、把调度筛选条件传入 `auth.Store`，并在重试链路中固化首次命中的账号类型。

**Modify:** `proxy/handler_anthropic.go`
用途：保持现有 Anthropic 下游翻译骨架，但在进入调度和执行前同样传入请求能力类型，使 Anthropic 下游也能命中 `api_key` 执行器。

**Modify:** `proxy/continuity.go`
用途：为重试上下文增加 `selected_account_type` 或等价元数据键，保证首次命中的账号类型能在重试链路中被固定使用。

**Test:** `admin/handler_test.go`
用途：覆盖 `api_key` 账号创建、列表返回结构、错误输入校验。

**Test:** `admin/import_json_test.go`
用途：补 `api_key` 导入/JSON 配置解析相关用例，确认不破坏现有 import 行为。

**Test:** `proxy/executor_test.go`
用途：覆盖 `ExecuteRequest` 按账号 `type` 分流、BaseURL 拼接、模型映射和未映射透传行为。

**Test:** `proxy/handler_test.go`
用途：覆盖 OpenAI 下游请求在 `api_key` 能力过滤、同类型重试约束上的行为。

**Test:** `auth/store_apikey_test.go`
用途：新增测试文件，覆盖 `loadFromDB` 解析 `type/base_url/capabilities/model_mapping` 和按请求过滤候选账号。

### Task 1: 定义 `api_key` 账号运行时配置与数据库读取辅助

**Files:**
- Create: `auth/account_config.go`
- Create: `auth/store_apikey_test.go`
- Modify: `database/postgres.go`
- Modify: `database/sqlite.go`
- Modify: `auth/store.go`

- [ ] **Step 1: 写运行时配置解析测试**

```go
func TestLoadFromDBLoadsAPIKeyAccountConfig(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	store := NewStore(db, cache.NewMemory(1), &database.SystemSettings{MaxConcurrency: 2, TestConcurrency: 1, TestModel: "gpt-5.4"})

	id, err := db.InsertATAccount(ctx, "provider-a", "sk-test", "")
	if err != nil {
		t.Fatalf("InsertATAccount() error = %v", err)
	}
	if err := db.UpdateAccountTypeAndCredentials(ctx, id, "api_key", map[string]any{
		"base_url": "https://provider.example.com/v1",
		"capabilities": map[string]any{
			"chat_completions": true,
			"responses":        false,
		},
		"model_mapping": map[string]any{
			"gpt-5.4": "qwen3.5",
		},
		"allow_unmapped_model_passthrough": false,
	}); err != nil {
		t.Fatalf("UpdateAccountTypeAndCredentials() error = %v", err)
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
	if got := acc.ModelMapping["gpt-5.4"]; got != "qwen3.5" {
		t.Fatalf("ModelMapping[gpt-5.4] = %q, want qwen3.5", got)
	}
}
```

- [ ] **Step 2: 运行测试，确认当前失败**

Run: `go test ./auth -run TestLoadFromDBLoadsAPIKeyAccountConfig -v`
Expected: FAIL，提示 `Account` 缺少 `Type/BaseURL/Capabilities/ModelMapping` 字段，或数据库 helper 未定义。

- [ ] **Step 3: 新增账号配置结构与 credentials 解析 helper**

```go
package auth

type AccountCapabilities struct {
	ChatCompletions bool
	Responses       bool
}

type AccountCapabilityProbe struct {
	ProbedAt         time.Time
	ChatCompletions  bool
	Responses        bool
	ChatMessage      string
	ResponsesMessage string
}

func parseAccountCapabilities(raw map[string]any) AccountCapabilities {
	return AccountCapabilities{
		ChatCompletions: database.MapBool(raw, "chat_completions"),
		Responses:       database.MapBool(raw, "responses"),
	}
}

func parseStringMapping(raw map[string]any) map[string]string {
	mapped := make(map[string]string)
	for k, v := range raw {
		if s, ok := v.(string); ok && strings.TrimSpace(k) != "" && strings.TrimSpace(s) != "" {
			mapped[strings.TrimSpace(k)] = strings.TrimSpace(s)
		}
	}
	return mapped
}
```

- [ ] **Step 4: 扩展 `Account` 与 `loadFromDB`**

```go
type Account struct {
	mu                          sync.RWMutex
	DBID                        int64
	Type                        string
	BaseURL                     string
	Capabilities                AccountCapabilities
	CapabilityProbe             AccountCapabilityProbe
	ModelMapping                map[string]string
	AllowUnmappedModelPassthrough bool
	RefreshToken                string
	AccessToken                 string
	// ... existing fields unchanged
}
```

```go
account := &Account{
	DBID:         row.ID,
	Type:         strings.TrimSpace(row.Type),
	RefreshToken: rt,
	ProxyURL:     proxy,
	HealthTier:   HealthTierWarm,
	AddedAt:      row.CreatedAt.UnixNano(),
}
if account.Type == "" {
	account.Type = "oauth"
}
if account.Type == "api_key" {
	account.BaseURL = strings.TrimSpace(row.GetCredential("base_url"))
	account.Capabilities = parseAccountCapabilities(database.MapObject(row.Credentials, "capabilities"))
	account.CapabilityProbe = parseAccountCapabilityProbe(database.MapObject(row.Credentials, "capabilities_probe"))
	account.ModelMapping = parseStringMapping(database.MapObject(row.Credentials, "model_mapping"))
	account.AllowUnmappedModelPassthrough = database.MapBool(row.Credentials, "allow_unmapped_model_passthrough")
}
```

- [ ] **Step 5: 补数据库 map helper**

```go
func MapObject(raw map[string]interface{}, key string) map[string]any {
	if raw == nil {
		return nil
	}
	v, ok := raw[key]
	if !ok || v == nil {
		return nil
	}
	if m, ok := v.(map[string]any); ok {
		return m
	}
	if m, ok := v.(map[string]interface{}); ok {
		return m
	}
	return nil
}

func MapBool(raw map[string]interface{}, key string) bool {
	if raw == nil {
		return false
	}
	v, ok := raw[key]
	if !ok || v == nil {
		return false
	}
	if b, ok := v.(bool); ok {
		return b
	}
	return false
}
```

- [ ] **Step 6: 重新运行测试，确认通过**

Run: `go test ./auth -run TestLoadFromDBLoadsAPIKeyAccountConfig -v`
Expected: PASS

- [ ] **Step 7: Commit**

```bash
git add auth/account_config.go auth/store.go auth/store_apikey_test.go database/postgres.go database/sqlite.go
git commit -m "feat: load api key account runtime config"
```

### Task 2: 后台支持 `api_key` 账号创建、列表返回和脱敏展示

**Files:**
- Modify: `admin/handler.go`
- Modify: `admin/responses.go`
- Create: `admin/account_apikey.go`
- Modify: `admin/handler_test.go`

- [ ] **Step 1: 写后台创建 `api_key` 账号的失败测试**

```go
func TestAddAPIKeyAccountRejectsMissingBaseURLAndCapabilities(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := newTestAdminHandler(t)

	body := `{
		"name":"provider-a",
		"type":"api_key",
		"access_token":"sk-test",
		"base_url":"",
		"capabilities":{},
		"model_mapping":{"gpt-5.4":"qwen3.5"}
	}`

	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/admin/accounts", strings.NewReader(body))
	ctx.Request.Header.Set("Content-Type", "application/json")

	h.AddAccount(ctx)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}
```

- [ ] **Step 2: 运行测试，确认当前失败**

Run: `go test ./admin -run TestAddAPIKeyAccountRejectsMissingBaseURLAndCapabilities -v`
Expected: FAIL，因为 `AddAccount` 只接受 refresh token 语义。

- [ ] **Step 3: 为 `api_key` 账号定义独立请求结构与写入 helper**

```go
type addAPIKeyAccountReq struct {
	Name                          string            `json:"name"`
	Type                          string            `json:"type"`
	AccessToken                   string            `json:"access_token"`
	BaseURL                       string            `json:"base_url"`
	ProxyURL                      string            `json:"proxy_url"`
	Capabilities                  map[string]bool   `json:"capabilities"`
	ModelMapping                  map[string]string `json:"model_mapping"`
	AllowUnmappedModelPassthrough bool              `json:"allow_unmapped_model_passthrough"`
}

func buildAPIKeyCredentials(req addAPIKeyAccountReq) map[string]any {
	return map[string]any{
		"access_token": req.AccessToken,
		"base_url": req.BaseURL,
		"capabilities": map[string]any{
			"chat_completions": req.Capabilities["chat_completions"],
			"responses":        req.Capabilities["responses"],
		},
		"model_mapping":                    req.ModelMapping,
		"allow_unmapped_model_passthrough": req.AllowUnmappedModelPassthrough,
	}
}
```

- [ ] **Step 4: 扩展 `AddAccount` 支持 `type=api_key`**

```go
if req.Type == "api_key" {
	if strings.TrimSpace(req.AccessToken) == "" {
		writeError(c, http.StatusBadRequest, "access_token 是必填字段")
		return
	}
	if strings.TrimSpace(req.BaseURL) == "" {
		writeError(c, http.StatusBadRequest, "base_url 是必填字段")
		return
	}
	if !req.Capabilities["chat_completions"] && !req.Capabilities["responses"] {
		writeError(c, http.StatusBadRequest, "至少启用一种上游接口能力")
		return
	}
	id, err := h.db.InsertAccountWithTypeAndCredentials(ctx, req.Name, "api_key", buildAPIKeyCredentials(req), req.ProxyURL)
	if err != nil {
		writeInternalError(c, err)
		return
	}
	acc := &auth.Account{
		DBID:                        id,
		Type:                        "api_key",
		AccessToken:                 req.AccessToken,
		BaseURL:                     req.BaseURL,
		ProxyURL:                    req.ProxyURL,
		Capabilities:                auth.AccountCapabilities{ChatCompletions: req.Capabilities["chat_completions"], Responses: req.Capabilities["responses"]},
		ModelMapping:                req.ModelMapping,
		AllowUnmappedModelPassthrough: req.AllowUnmappedModelPassthrough,
	}
	h.store.AddAccount(acc)
	c.JSON(http.StatusOK, createAccountResponse{ID: id, Message: "API Key 账号已添加"})
	return
}
```

- [ ] **Step 5: 扩展列表返回结构**

```go
type accountResponse struct {
	ID                             int64             `json:"id"`
	Name                           string            `json:"name"`
	Type                           string            `json:"type"`
	BaseURL                        string            `json:"base_url,omitempty"`
	Capabilities                   map[string]bool   `json:"capabilities,omitempty"`
	CapabilityProbe                map[string]any    `json:"capabilities_probe,omitempty"`
	ModelMappingCount              int               `json:"model_mapping_count,omitempty"`
	AllowUnmappedModelPassthrough  bool              `json:"allow_unmapped_model_passthrough,omitempty"`
	// ... existing fields retained
}
```

- [ ] **Step 6: 重新运行后台测试，确认通过**

Run: `go test ./admin -run 'TestAddAPIKeyAccountRejectsMissingBaseURLAndCapabilities|TestRefreshAccountRejectsInvalidID' -v`
Expected: PASS

- [ ] **Step 7: Commit**

```bash
git add admin/handler.go admin/responses.go admin/account_apikey.go admin/handler_test.go
git commit -m "feat: add admin api key account management"
```

### Task 3: 探测 `api_key` 账号的 `chat/completions` 与 `responses` 能力建议值

**Files:**
- Modify: `admin/test_connection.go`
- Create: `admin/account_apikey.go`
- Modify: `admin/handler_test.go`

- [ ] **Step 1: 写 `api_key` 探测结果回填测试**

```go
func TestTestConnectionStoresAPIKeyCapabilityProbe(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := newTestAdminHandler(t)
	accountID := seedAPIKeyRuntimeAccount(t, h, map[string]any{
		"base_url": "https://provider.example.com/v1",
		"capabilities": map[string]any{"chat_completions": false, "responses": false},
	})

	orig := proxy.APIKeyProbeFunc
	defer func() { proxy.APIKeyProbeFunc = orig }()
	proxy.APIKeyProbeFunc = func(ctx context.Context, acc *auth.Account) (auth.AccountCapabilityProbe, error) {
		return auth.AccountCapabilityProbe{
			ChatCompletions:  true,
			Responses:        false,
			ChatMessage:      "ok",
			ResponsesMessage: "404",
			ProbedAt:         time.Date(2026, 4, 9, 12, 0, 0, 0, time.UTC),
		}, nil
	}

	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(accountID, 10)}}
	ctx.Request = httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/admin/accounts/%d/test", accountID), nil)

	h.TestConnection(ctx)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	row := mustGetAccountRow(t, h.db, accountID)
	probe := database.MapObject(row.Credentials, "capabilities_probe")
	if !database.MapBool(probe, "chat_completions") {
		t.Fatalf("probe chat_completions = false, want true")
	}
}
```

- [ ] **Step 2: 运行测试，确认当前失败**

Run: `go test ./admin -run TestTestConnectionStoresAPIKeyCapabilityProbe -v`
Expected: FAIL，因为当前 `TestConnection` 仅支持 Codex/OAuth 响应流测试。

- [ ] **Step 3: 为 `api_key` 账号增加探测函数分流**

```go
func (h *Handler) TestConnection(c *gin.Context) {
	// ... parse id and find account
	account.Mu().RLock()
	accType := account.Type
	account.Mu().RUnlock()

	if accType == "api_key" {
		h.testAPIKeyConnection(c, account)
		return
	}

	// existing oauth test path remains unchanged
}
```

```go
func (h *Handler) testAPIKeyConnection(c *gin.Context, account *auth.Account) {
	probe, err := proxy.ProbeAPIKeyCapabilities(c.Request.Context(), account)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	if err := h.db.UpdateCredentials(c.Request.Context(), account.DBID, map[string]any{
		"capabilities_probe": map[string]any{
			"probed_at":          probe.ProbedAt.Format(time.RFC3339),
			"chat_completions":   probe.ChatCompletions,
			"responses":          probe.Responses,
			"chat_message":       probe.ChatMessage,
			"responses_message":  probe.ResponsesMessage,
		},
	}); err != nil {
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"probe": probe})
}
```

- [ ] **Step 4: 重新运行测试，确认通过**

Run: `go test ./admin -run TestTestConnectionStoresAPIKeyCapabilityProbe -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add admin/test_connection.go admin/account_apikey.go admin/handler_test.go
git commit -m "feat: probe api key account capabilities"
```

### Task 4: 给调度器增加请求能力与账号类型过滤输入

**Files:**
- Create: `auth/account_filter.go`
- Modify: `auth/store.go`
- Modify: `auth/store_apikey_test.go`
- Modify: `proxy/continuity.go`

- [ ] **Step 1: 写按能力与模型映射过滤账号的测试**

```go
func TestNextExcludingFiltersAPIKeyByCapabilityAndModelMapping(t *testing.T) {
	store := newTestStoreWithAccounts(t,
		&Account{DBID: 1, Type: "api_key", AccessToken: "sk-a", Capabilities: AccountCapabilities{ChatCompletions: true}, ModelMapping: map[string]string{"gpt-5.4": "qwen3.5"}},
		&Account{DBID: 2, Type: "api_key", AccessToken: "sk-b", Capabilities: AccountCapabilities{Responses: true}, ModelMapping: map[string]string{"gpt-5.4": "qwen-plus"}},
	)

	filter := AccountSelectionFilter{RequestCapability: RequestCapabilityChatCompletions, Model: "gpt-5.4"}
	acc := store.NextExcludingFiltered(nil, filter)
	if acc == nil || acc.DBID != 1 {
		t.Fatalf("selected account = %+v, want DBID 1", acc)
	}
}
```

- [ ] **Step 2: 运行测试，确认当前失败**

Run: `go test ./auth -run TestNextExcludingFiltersAPIKeyByCapabilityAndModelMapping -v`
Expected: FAIL，因为当前 `NextExcluding` 不接受过滤参数。

- [ ] **Step 3: 定义选择过滤结构与请求类型常量**

```go
type RequestCapability string

const (
	RequestCapabilityChatCompletions RequestCapability = "chat_completions"
	RequestCapabilityResponses       RequestCapability = "responses"
)

type AccountSelectionFilter struct {
	RequestCapability   RequestCapability
	Model               string
	LockedAccountType   string
}
```

- [ ] **Step 4: 在 `auth.Store` 增加带过滤条件的新入口**

```go
func (s *Store) NextExcludingFiltered(exclude map[int64]bool, filter AccountSelectionFilter) *Account {
	s.mu.RLock()
	defer s.mu.RUnlock()
	// clone existing NextExcluding selection loop
	// skip account when !accountMatchesFilter(acc, filter)
}

func accountMatchesFilter(acc *Account, filter AccountSelectionFilter) bool {
	if acc == nil {
		return false
	}
	if filter.LockedAccountType != "" && acc.Type != filter.LockedAccountType {
		return false
	}
	if acc.Type != "api_key" {
		return true
	}
	if !supportsCapability(acc, filter.RequestCapability) {
		return false
	}
	return apiKeyAccountSupportsModel(acc, filter.Model)
}
```

- [ ] **Step 5: 在连续性或请求上下文元数据里加入首次命中账号类型键**

```go
const SelectedAccountTypeMetadataKey = "selected_account_type"
```

- [ ] **Step 6: 重新运行测试，确认通过**

Run: `go test ./auth -run TestNextExcludingFiltersAPIKeyByCapabilityAndModelMapping -v`
Expected: PASS

- [ ] **Step 7: Commit**

```bash
git add auth/account_filter.go auth/store.go auth/store_apikey_test.go proxy/continuity.go
git commit -m "feat: add account selection filter for api key execution"
```

### Task 5: 新增 OpenAI-compatible `api_key` 执行器与模型映射逻辑

**Files:**
- Create: `proxy/request_capability.go`
- Create: `proxy/model_mapping.go`
- Create: `proxy/executor_apikey.go`
- Modify: `proxy/executor.go`
- Modify: `proxy/executor_test.go`

- [ ] **Step 1: 写按账号类型分流执行器的失败测试**

```go
func TestExecuteRequestRoutesAPIKeyAccountToOpenAICompatibleExecutor(t *testing.T) {
	account := &auth.Account{
		DBID:        7,
		Type:        "api_key",
		AccessToken: "sk-test",
		BaseURL:     "https://provider.example.com/v1",
		Capabilities: auth.AccountCapabilities{Responses: true},
		ModelMapping: map[string]string{"gpt-5.4": "qwen3.5"},
	}

	orig := APIKeyExecuteFunc
	defer func() { APIKeyExecuteFunc = orig }()
	called := false
	APIKeyExecuteFunc = func(ctx context.Context, account *auth.Account, requestBody []byte, capability RequestCapability, proxyOverride string, headers http.Header) (*http.Response, error) {
		called = true
		if capability != RequestCapabilityResponses {
			t.Fatalf("capability = %q, want responses", capability)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"id":"r1"}`)), Header: make(http.Header)}, nil
	}

	_, err := ExecuteRequest(context.Background(), account, []byte(`{"model":"gpt-5.4"}`), "", "", "", nil, nil, false, RequestCapabilityResponses)
	if err != nil {
		t.Fatalf("ExecuteRequest() error = %v", err)
	}
	if !called {
		t.Fatal("expected APIKeyExecuteFunc to be called")
	}
}
```

- [ ] **Step 2: 运行测试，确认当前失败**

Run: `go test ./proxy -run TestExecuteRequestRoutesAPIKeyAccountToOpenAICompatibleExecutor -v`
Expected: FAIL，因为当前 `ExecuteRequest` 只有 Codex 路径且签名不接受能力参数。

- [ ] **Step 3: 抽出请求能力与模型映射 helper**

```go
func ApplyAPIKeyModelMapping(account *auth.Account, rawBody []byte) ([]byte, string, error) {
	model := strings.TrimSpace(gjson.GetBytes(rawBody, "model").String())
	if model == "" {
		return rawBody, "", nil
	}
	if mapped, ok := account.ModelMapping[model]; ok {
		body, err := sjson.SetBytes(rawBody, "model", mapped)
		return body, mapped, err
	}
	if account.AllowUnmappedModelPassthrough {
		return rawBody, model, nil
	}
	return nil, "", fmt.Errorf("模型 %s 未配置映射", model)
}
```

- [ ] **Step 4: 实现 `api_key` 执行器**

```go
var APIKeyExecuteFunc = executeAPIKeyRequest

func executeAPIKeyRequest(ctx context.Context, account *auth.Account, requestBody []byte, capability RequestCapability, proxyOverride string, headers http.Header) (*http.Response, error) {
	body, _, err := ApplyAPIKeyModelMapping(account, requestBody)
	if err != nil {
		return nil, ErrBadRequest(err.Error())
	}
	endpoint, err := buildAPIKeyEndpoint(account.BaseURL, capability)
	if err != nil {
		return nil, ErrInternalError("无效的 base_url", err)
	}
	// create request with Bearer api key
	// send using pooled client keyed by account + proxy
	return client.Do(req)
}
```

- [ ] **Step 5: 在 `ExecuteRequest` 入口按 `type` 分流**

```go
func ExecuteRequest(ctx context.Context, account *auth.Account, requestBody []byte, sessionID string, proxyOverride string, apiKey string, deviceCfg *DeviceProfileConfig, headers http.Header, useWebsocket bool, capability RequestCapability) (*http.Response, error) {
	if account != nil {
		account.Mu().RLock()
		accType := account.Type
		account.Mu().RUnlock()
		if accType == "api_key" {
			return APIKeyExecuteFunc(ctx, account, requestBody, capability, proxyOverride, headers)
		}
	}
	return executeCodexRequest(ctx, account, requestBody, sessionID, proxyOverride, apiKey, deviceCfg, headers, useWebsocket)
}
```

- [ ] **Step 6: 重新运行测试，确认通过**

Run: `go test ./proxy -run TestExecuteRequestRoutesAPIKeyAccountToOpenAICompatibleExecutor -v`
Expected: PASS

- [ ] **Step 7: Commit**

```bash
git add proxy/request_capability.go proxy/model_mapping.go proxy/executor_apikey.go proxy/executor.go proxy/executor_test.go
git commit -m "feat: add openai compatible api key executor"
```

### Task 6: 在 OpenAI 与 Anthropic 下游入口接入请求能力、过滤调度与同类型重试

**Files:**
- Modify: `proxy/handler.go`
- Modify: `proxy/handler_anthropic.go`
- Modify: `proxy/handler_test.go`
- Modify: `proxy/continuity.go`

- [ ] **Step 1: 写 OpenAI 下游首次命中 `api_key` 后重试仍锁定 `api_key` 的测试**

```go
func TestChatCompletionsRetryStaysOnInitiallySelectedAccountType(t *testing.T) {
	h, store := newTestProxyHandler(t)
	store.ReplaceAccounts([]*auth.Account{
		{DBID: 1, Type: "api_key", AccessToken: "sk-a", Capabilities: auth.AccountCapabilities{ChatCompletions: true}, ModelMapping: map[string]string{"gpt-5.4": "qwen3.5"}},
		{DBID: 2, Type: "oauth", AccessToken: "at-b"},
	})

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
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"id":"ok"}`)), Header: make(http.Header)}, nil
	}

	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"gpt-5.4","messages":[{"role":"user","content":"hi"}]}`))
	ctx.Request.Header.Set("Content-Type", "application/json")

	h.ChatCompletions(ctx)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}
```

- [ ] **Step 2: 运行测试，确认当前失败**

Run: `go test ./proxy -run TestChatCompletionsRetryStaysOnInitiallySelectedAccountType -v`
Expected: FAIL，因为当前 handler 调度不传过滤条件，也没有锁定首次命中账号类型。

- [ ] **Step 3: 在 OpenAI 下游入口识别请求能力并传入调度器**

```go
selection := auth.AccountSelectionFilter{
	RequestCapability: RequestCapabilityResponses,
	Model:             strings.TrimSpace(gjson.GetBytes(rawBody, "model").String()),
	LockedAccountType: metadataString(meta, SelectedAccountTypeMetadataKey),
}
account, proxyURL := h.store.WaitForSessionAvailableFiltered(ctx, continuity.Key, 15*time.Second, exclude, selection)
```

- [ ] **Step 4: 在首次命中账号后写入账号类型锁定元数据**

```go
if account != nil {
	meta[SelectedAccountTypeMetadataKey] = account.Type
}
```

- [ ] **Step 5: 在 Anthropic 下游入口复用同样的能力与类型锁定**

```go
selection := auth.AccountSelectionFilter{
	RequestCapability: translatedCapability,
	Model:             translatedModel,
	LockedAccountType: metadataString(meta, SelectedAccountTypeMetadataKey),
}
```

- [ ] **Step 6: 重新运行测试，确认通过**

Run: `go test ./proxy -run TestChatCompletionsRetryStaysOnInitiallySelectedAccountType -v`
Expected: PASS

- [ ] **Step 7: Commit**

```bash
git add proxy/handler.go proxy/handler_anthropic.go proxy/handler_test.go proxy/continuity.go
git commit -m "feat: route requests by capability with same-type retries"
```

### Task 7: 整理计划覆盖范围所需的最小集成回归并更新文档引用

**Files:**
- Modify: `docs/superpowers/specs/2026-04-09-openai-apikey-upstream-design.md`
- Modify: `docs/superpowers/plans/2026-04-09-openai-apikey-upstream-implementation-plan.md`
- Test: `auth/store_apikey_test.go`
- Test: `admin/handler_test.go`
- Test: `proxy/executor_test.go`
- Test: `proxy/handler_test.go`

- [ ] **Step 1: 运行本计划涉及的最小回归测试集合**

Run: `go test ./auth ./admin ./proxy -run 'TestLoadFromDBLoadsAPIKeyAccountConfig|TestAddAPIKeyAccountRejectsMissingBaseURLAndCapabilities|TestTestConnectionStoresAPIKeyCapabilityProbe|TestExecuteRequestRoutesAPIKeyAccountToOpenAICompatibleExecutor|TestChatCompletionsRetryStaysOnInitiallySelectedAccountType' -v`
Expected: PASS

- [ ] **Step 2: 将最终采用的请求能力常量、账号级字段名与实现文件路径回写到计划文档，防止执行时名称漂移**

```markdown
- Runtime account fields: `Type`, `BaseURL`, `Capabilities`, `CapabilityProbe`, `ModelMapping`, `AllowUnmappedModelPassthrough`
- Request capability constants: `RequestCapabilityChatCompletions`, `RequestCapabilityResponses`
- Retry metadata key: `selected_account_type`
```

- [ ] **Step 3: 再次扫描计划中的占位词和名称不一致项**

Run: `grep -n "TODO\|TBD\|implement later\|fill in details" docs/superpowers/plans/2026-04-09-openai-apikey-upstream-implementation-plan.md`
Expected: no output

- [ ] **Step 4: Commit**

```bash
git add docs/superpowers/specs/2026-04-09-openai-apikey-upstream-design.md docs/superpowers/plans/2026-04-09-openai-apikey-upstream-implementation-plan.md auth/store_apikey_test.go admin/handler_test.go proxy/executor_test.go proxy/handler_test.go
git commit -m "docs: finalize api key upstream implementation plan"
```
