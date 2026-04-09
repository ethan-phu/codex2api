# OpenAI API Key Upstream Design

## Goal

在不破坏现有 `oauth/auth` 上游链路的前提下，为项目新增 `api_key` 类型账号支持，使系统可以将现有 OpenAI 风格和 Anthropic 风格下游请求，经由现有统一翻译与调度骨架，转发到 OpenAI-compatible 上游服务。

本次设计聚焦以下能力：

1. 新增 `api_key` 类型账号。
2. 支持账号级 `base_url` 配置。
3. 支持账号级上游接口能力配置：`chat/completions` 与 `responses`。
4. 支持“手动勾选 + 测试探测建议值回填”的能力管理方式。
5. 支持 `api_key` 账号级模型映射：下游模型名映射到上游模型名。
6. 复用现有调度逻辑，执行阶段按账号 `type` 分流。

本次不包含以下范围：

1. 不新增新的上游厂商抽象层。
2. 不引入 `platform` 作为运行时主维度。
3. 不单独为 `api_key` 重写调度器或账号池。
4. 不在本 spec 中展开测试策略、灰度发布方案。

## Existing Context

当前项目已经具备以下基础：

1. OpenAI 风格下游入口：`/v1/chat/completions`、`/v1/responses`，入口位于 `proxy/handler.go`。
2. Anthropic 风格下游入口：`/v1/messages`，入口位于 `proxy/handler_anthropic.go`。
3. 统一账号调度骨架位于 `auth/store.go`，已经实现健康度、冷却、并发、重试、会话绑定等逻辑。
4. 数据库 `accounts` 表已经有 `type` 字段，默认值为 `oauth`。
5. 现有 `oauth` 账号链路已经包含 token 刷新、缓存、错误分类、状态回写。

因此，这次设计的目标不是重写账号体系，而是在现有骨架上增加一条 `api_key` 执行分支。

## Core Decisions

### 1. 账号类型只使用 `type`

本次运行时建模不新增 `platform` 维度，只使用 `type` 区分上游执行语义。

支持的账号类型：

1. `oauth`
   表示现有 auth 上游账号，继续走当前 OAuth/refresh token 链路。
2. `api_key`
   表示 OpenAI-compatible 上游账号，使用固定 API Key 和账号级 `base_url`。

`type` 由用户在界面创建或编辑账号时明确指定，不由系统推断。

### 2. 调度骨架复用，不新增账号池

本次不创建新的账号池或新的平台层调度。

沿用现有 `auth.Store`：

1. 继续负责账号可用性判断。
2. 继续负责健康度排序。
3. 继续负责并发上限控制。
4. 继续负责冷却与换号重试。

新增的逻辑只放在两个位置：

1. 候选过滤：根据请求类型、账号能力、模型映射判断账号是否可执行当前请求。
2. 执行分流：根据账号 `type` 选择最终上游执行器。

### 3. Anthropic 下游继续复用现有翻译链路

Anthropic 下游请求不单独开新链路。

处理方式保持为：

1. Anthropic 请求先按现有逻辑翻译为内部统一请求结构。
2. 进入同一套调度逻辑。
3. 选中账号后，若账号为 `oauth`，走现有 auth 执行器；若账号为 `api_key`，走 OpenAI-compatible API Key 执行器。

这样可保证系统内部继续只有一套“下游协议翻译 -> 调度 -> 执行”的主骨架。

### 4. 同类型重试是硬规则

一次请求在第一次选中账号后，必须固定本次请求的账号类型。

规则如下：

1. 第一次命中 `oauth` 账号，后续重试只能继续选择 `oauth` 账号。
2. 第一次命中 `api_key` 账号，后续重试只能继续选择 `api_key` 账号。

这样可以避免同一请求在重试过程中跨类型切换，导致：

1. 上游响应语义漂移。
2. 错误表现不一致。
3. 问题难以复现和排查。

## Account Model

### Runtime Account Additions

运行时 `Account` 需要补充以下字段：

1. `Type string`
   对应数据库 `accounts.type`。
2. `BaseURL string`
   从 `credentials.base_url` 读取，仅对 `api_key` 账号生效。
3. `Capabilities AccountCapabilities`
   仅对 `api_key` 账号生效，用于描述支持的上游接口能力。
4. `CapabilityProbe AccountCapabilityProbe`
   用于记录最近探测结果和建议值。
5. `ModelMapping map[string]string`
   仅对 `api_key` 账号生效，下游模型名映射到上游模型名。
6. `AllowUnmappedModelPassthrough bool`
   是否允许未映射模型原样透传到上游。

### Credentials Schema

新增或约定以下 `credentials` 字段：

1. `access_token`
   对 `api_key` 账号存储 API Key。
2. `base_url`
   账号级上游根地址。
3. `capabilities`
   账号级能力配置对象。
4. `capabilities_probe`
   最近探测结果与建议值。
5. `model_mapping`
   字典结构，下游模型名到上游模型名。
6. `allow_unmapped_model_passthrough`
   布尔值。

建议 JSON 结构示例：

```json
{
  "access_token": "sk-xxx",
  "base_url": "https://provider.example.com/v1",
  "capabilities": {
    "chat_completions": true,
    "responses": false
  },
  "capabilities_probe": {
    "probed_at": "2026-04-09T12:00:00Z",
    "chat_completions": true,
    "responses": false,
    "chat_message": "ok",
    "responses_message": "404 not found"
  },
  "model_mapping": {
    "gpt-5.4": "qwen3.5",
    "gpt-4.1-mini": "qwen-turbo"
  },
  "allow_unmapped_model_passthrough": false
}
```

数据库表结构本次无需新增字段，沿用现有 `type` 和 `credentials` 即可。

## Admin and Account Management

### 1. 创建与编辑 `api_key` 账号

管理界面需要支持创建和编辑 `api_key` 账号，至少包含以下字段：

1. 名称。
2. 账号类型。
3. API Key。
4. BaseURL。
5. 代理。
6. 支持 `chat/completions`。
7. 支持 `responses`。
8. 模型映射。
9. 是否允许未映射模型透传。

### 2. 能力配置模式

能力配置采取“双来源”模式：

1. 用户手动勾选是最终配置。
2. 测试探测只生成建议值，不强制覆盖用户配置。

因此后台应同时展示：

1. 当前启用能力。
2. 最近探测建议值。
3. 最近探测时间。
4. 最近探测失败原因。

### 3. 模型映射配置

模型映射仅对 `api_key` 账号生效。

界面需要支持：

1. 以表格形式逐条维护。
2. 左侧填写下游模型名。
3. 右侧填写上游模型名。
4. 增删行操作。
5. 开关 `allow_unmapped_model_passthrough`。

系统不自动推断模型映射。
模型映射由用户显式维护。

### 4. 敏感信息规则

API Key 相关信息遵守以下规则：

1. API Key 只允许写入，不明文回显。
2. 列表页和日志中仅展示脱敏值。
3. BaseURL 可明文展示。

## Request Classification

在进入调度前，系统需要为每个内部请求标记一个“请求能力类型”。

本次至少支持：

1. `chat_completions`
2. `responses`

来源规则：

1. OpenAI 下游 `chat/completions` 对应 `chat_completions`。
2. OpenAI 下游 `responses` 对应 `responses`。
3. Anthropic 下游请求在转换到内部结构后，由当前翻译逻辑明确其最终要走的内部能力类型。

这个标签只表示本次请求需要的上游接口能力，不决定最终使用 `oauth` 还是 `api_key`。

## Candidate Filtering Before Scheduling

在现有调度器选择账号前，需要增加两层候选过滤。

### 1. 接口能力过滤

对于 `api_key` 账号：

1. 请求类型为 `chat_completions` 时，要求 `capabilities.chat_completions == true`。
2. 请求类型为 `responses` 时，要求 `capabilities.responses == true`。

对于 `oauth` 账号：

1. 继续沿用现有链路能力假设。
2. 不引入账号级能力勾选。

### 2. 模型可执行性过滤

仅对 `api_key` 账号增加模型可执行性判断。

规则如下：

1. 若当前下游模型名在 `model_mapping` 中存在映射，则账号可执行。
2. 若不存在映射，但 `allow_unmapped_model_passthrough == true`，则账号可执行。
3. 若不存在映射，且不允许透传，则账号不可执行，不进入候选。

这条规则的目的，是避免调度器选中一个“接口支持，但模型无法实际执行”的账号。

## Execution Routing

调度选中账号后，执行阶段按账号 `type` 分流。

### `oauth`

继续走现有 auth 上游执行逻辑：

1. token 刷新。
2. token cache。
3. refresh lock。
4. 现有错误分类与状态回写。

### `api_key`

走新增 OpenAI-compatible API Key 执行器。

该执行器负责：

1. 读取账号级 `base_url`。
2. 校验接口能力。
3. 校验并应用模型映射。
4. 组装目标 URL。
5. 注入 `Authorization: Bearer <api_key>`。
6. 发起对 OpenAI-compatible 上游的请求。
7. 处理流式和非流式响应。
8. 将错误映射回现有状态体系。

## API Key Executor Behavior

### 1. BaseURL 规范化

后台保存用户输入的原始 `base_url`。
执行阶段通过统一 helper 做规范化：

1. 去除尾部 `/`。
2. 避免重复拼接 `/v1`。
3. 按请求类型拼接最终路径。

这样可以降低因用户填写形式不同导致的双斜杠、重复 `/v1` 等问题。

### 2. 请求改写

仅对 `api_key` 账号做以下改写：

1. 根据请求能力决定目标路径是 `chat/completions` 还是 `responses`。
2. 读取原始下游模型名。
3. 若存在映射，则替换为上游模型名。
4. 若不存在映射但允许透传，则保留原模型名。
5. 若不存在映射且不允许透传，则视为该账号不可执行。

### 3. 响应处理

对 OpenAI-compatible 返回采取尽量透传策略：

1. 非流式响应直接透传主体与状态码。
2. 流式响应继续走现有流式写回骨架。
3. 必要时统一错误外观，但不在本次设计中增加新的协议转换层。

## Capability Probe

能力探测是账号级功能，仅对 `api_key` 账号生效。

### 目标

给出两个接口能力的建议值：

1. `chat/completions`
2. `responses`

### 规则

1. 探测 `chat/completions` 时，发送最小化探测请求。
2. 探测 `responses` 时，发送最小化探测请求。
3. 探测结果写入 `capabilities_probe`。
4. 探测结果不自动覆盖用户已保存的能力配置。

### 非目标

模型映射不做自动探测。
原因是系统无法可靠推断“下游业务模型名”应该对应哪个上游模型。

可选增强是：

1. 提供拉取 `/models` 的辅助能力。
2. 将返回结果展示给用户，辅助用户手工维护模型映射。

但该能力不是本次主设计的强依赖。

## Cache and State Handling

### `oauth`

继续使用现有：

1. access token cache。
2. refresh lock。
3. wait for refresh complete。

### `api_key`

不使用 refresh token 相关缓存和锁。

但仍然要进入统一状态反馈闭环：

1. 401/403 归类为认证或权限错误。
2. 429 归类为限流并触发冷却。
3. 5xx 归类为上游服务错误。
4. 超时与连接错误归类为传输错误。

因此，`api_key` 不复用 token 刷新机制，但复用账号状态、健康度、并发控制和失败反馈体系。

## Logging and Persistence

为了让这次设计可观测且便于运营，需要保留以下日志与持久化信息：

1. 账号类型。
2. 脱敏后的 BaseURL。
3. 请求能力类型。
4. 命中的账号类型。
5. 是否应用了模型映射。
6. 模型映射后的目标模型名。
7. 最近探测结果与时间。

不得记录以下敏感信息：

1. 完整 API Key。
2. 明文 Authorization 头。

## Implementation Boundaries

本设计落地时，建议代码边界如下：

1. `auth/store.go`
   负责账号加载、调度、同类型重试约束。
2. `proxy/handler.go`
   继续负责 OpenAI 风格下游入口。
3. `proxy/handler_anthropic.go`
   继续负责 Anthropic 风格下游入口与翻译入口。
4. 新增或扩展执行层文件
   负责 `oauth` 与 `api_key` 执行器分流。
5. `admin/handler.go`
   负责 `api_key` 账号创建、编辑、测试探测、能力配置与模型映射管理。
6. `database/postgres.go` 与 `database/sqlite.go`
   负责将 `type` 与 `credentials` 中新增配置稳定读写。

## Final Scope for Planning

后续 implementation plan 需要覆盖以下范围：

1. 运行时 `Account` 接入 `type`、`base_url`、能力配置与模型映射。
2. 管理后台支持 `api_key` 账号创建、编辑与探测。
3. 调度前增加能力与模型可执行性过滤。
4. 执行阶段按 `type` 分流。
5. 新增 OpenAI-compatible API Key 执行器。
6. 固化同类型重试规则。

不需要在后续 plan 中展开：

1. 测试策略。
2. 灰度发布方案。
3. 多厂商平台抽象。
