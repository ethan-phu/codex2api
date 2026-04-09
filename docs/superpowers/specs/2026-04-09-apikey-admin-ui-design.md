# API Key Admin UI Design

## Goal

在现有后台 `Accounts` 页中新增对 `api_key` 类型账号的完整管理能力，采用“页内完成”的交互模式，不新增独立的 Provider 页面。该设计聚焦前端管理体验，包括列表展示、添加 API Key 账号弹窗、模型映射编辑器、能力勾选、推荐路径提示，以及后续可扩展的探测结果展示区。

本次设计的目标是让运营和开发人员在同一个账号管理页面里完成 `oauth` 与 `api_key` 两类账号的识别、创建和基础管理，不需要切换到新的管理页面。

## Scope

本次前端 UI 设计覆盖：

1. `Accounts` 页列表增强。
2. `添加账号` 入口调整为多类型入口。
3. `添加 API Key 账号` 弹窗。
4. 模型映射编辑表单。
5. 推荐路径提示：`/v1/responses`。
6. 为后续探测结果展示预留布局。

本次设计不包含：

1. 独立 Provider 管理页。
2. 与 Settings 页重叠的配置入口。
3. 新的全局系统设置面板。
4. 复杂的多步向导。

## Existing Context

当前前端已有以下基础：

1. 页面结构位于 `frontend/src/pages/Accounts.tsx`。
2. API 封装位于 `frontend/src/api.ts`。
3. 类型定义位于 `frontend/src/types.ts`。
4. 当前后台账号列表已经能返回 `type`、`base_url`、`recommended_path` 等字段。
5. 当前后端已具备 `api_key` 账号的基础创建和探测能力。

因此，本次设计不需要新增前端页面体系，而是在现有账号页面内扩展交互。

## Core Decision

### 在 `Accounts` 页内完成全部入口

本次采用“Accounts 页内完成”的模式：

1. 列表页统一展示 `oauth` 和 `api_key` 账号。
2. 顶部 `添加账号` 操作拆分为两种类型。
3. `api_key` 账号通过弹窗完成新增和后续编辑。

这样可以保留“账号就是账号”的心智模型，避免把 `api_key` 再拆成独立管理域。

## Page Structure

### 1. 顶部操作区

当前账号页顶部操作区调整为一个主入口：

- 主按钮：`添加账号`

点击后展开两种选项：

1. `OAuth / Refresh Token`
2. `API Key / OpenAI-Compatible`

这样做的原因：

1. 保持顶部操作区简洁。
2. 给后续更多账号类型留出扩展空间。
3. 避免同时摆放多个大按钮造成视觉噪音。

### 2. 列表区增强

账号列表保留现有主字段，同时新增以下列：

1. `类型`
   - `oauth`
   - `api_key`

2. `Base URL`
   - `api_key` 账号显示真实值
   - `oauth` 账号显示 `-`

3. `推荐路径`
   - `api_key` 固定显示 `/v1/responses`
   - `oauth` 账号显示 `-`

4. `能力`
   - 用标签展示 `chat/completions`
   - 用标签展示 `responses`

5. `映射数`
   - 展示模型映射条数

列表目标是“可快速识别和排查”，而不是承载所有编辑行为。

### 3. API Key 弹窗

新增统一弹窗：

`API Key 账号配置`

该弹窗用于：

1. 新建 `api_key` 账号。
2. 后续扩展为编辑 `api_key` 账号。

## API Key Modal Layout

弹窗分为 4 个区块。

### 区块一：基础信息

字段：

1. 名称
2. API Key
3. Base URL
4. 代理 URL

规则：

1. API Key 输入框支持粘贴，但不在编辑场景回显原始值。
2. Base URL 是必填项。
3. 代理 URL 是可选项。

### 区块二：接口能力

字段：

1. `chat/completions`
2. `responses`

规则：

1. 至少启用一种能力。
2. 默认只勾选 `responses`。

该区块下方展示固定提示：

`对于大多数 OpenAI-compatible 供应商，推荐优先使用 /v1/responses。`

这条提示不是错误提示，而是策略提示。

### 区块三：模型映射

采用表格式编辑，而不是 JSON 大文本框。

每行两个输入框：

1. 下游模型名
2. 上游模型名

并提供：

1. `添加一行`
2. `删除当前行`

区块底部新增一个开关：

`允许未映射模型透传`

说明：

1. 开启后，若某个模型未配置映射，则原样透传到上游。
2. 关闭后，未映射模型视为不可执行。

### 区块四：探测结果

本次界面设计要预留探测结果展示位，即使实现时可分阶段落地。

展示内容：

1. 最近探测时间
2. `chat/completions` 建议值
3. `responses` 建议值
4. 最近探测说明或失败原因
5. `重新探测` 按钮

关键规则：

1. 探测结果是“建议值”，不是“最终启用值”。
2. 当前手动勾选值必须和探测建议值视觉区分。
3. 不允许探测自动覆盖用户配置。

## Interaction Rules

### 新建账号默认值

新建 `api_key` 账号时默认：

1. `responses = true`
2. `chat/completions = false`
3. `allow_unmapped_model_passthrough = false`
4. 模型映射表默认提供一行空行

该默认值与当前真实供应商验证结果一致。

### 列表到弹窗的入口

列表中 `api_key` 账号建议提供：

1. `编辑`
2. `测试/探测`

如果首期不做完整编辑，也应至少保留按钮位置，避免后续布局突变。

### 错误反馈

弹窗中的校验错误以字段内联提示为主：

1. Base URL 为空。
2. API Key 为空。
3. 未启用任何能力。
4. 模型映射行不完整。

不要把这类错误只放到全局 Toast。

## Frontend Data Model Changes

### `AccountRow`

`frontend/src/types.ts` 中的 `AccountRow` 需要补充：

1. `type?: string`
2. `base_url?: string`
3. `recommended_path?: string`
4. `capabilities?: { chat_completions?: boolean; responses?: boolean }`
5. `capabilities_probe?: { ... }`
6. `model_mapping_count?: number`
7. `allow_unmapped_model_passthrough?: boolean`

### 新增前端请求类型

建议新增专门的：

1. `CreateAPIKeyAccountRequest`
2. `UpdateAPIKeyAccountRequest`

不建议继续把 `oauth` 与 `api_key` 共用一个松散的大请求结构，否则类型会越来越混乱。

## API Layer Changes

前端 `frontend/src/api.ts` 建议新增封装：

1. `createAPIKeyAccount()`
2. `updateAPIKeyAccount()`
3. `probeAPIKeyAccount()`

如果首期后端还没有完整更新接口，可先只落：

1. `createAPIKeyAccount()`
2. `probeAPIKeyAccount()`

## Recommended Delivery Order

### Phase 1

先落地：

1. 列表展示新增字段。
2. `添加账号` 下拉入口。
3. `添加 API Key 账号` 弹窗。
4. 模型映射表单。
5. 推荐路径提示。

### Phase 2

再补：

1. 编辑 `api_key` 账号。
2. 探测结果展示。
3. 探测按钮联动。

这样的分阶段可以避免一次性把前后端都拉得太大。

## Final Recommendation

本次前端后台配置以 `Accounts` 页内完成为核心模式。

默认策略明确为：

1. `api_key` 供应商优先推荐 `/v1/responses`
2. `chat/completions` 保留兼容入口
3. 模型映射采用表格式编辑
4. 探测建议值和手动配置值必须分离展示

这套设计最符合当前真实供应商验证结果，也最适合在不新增独立页面的前提下快速落地。
