# API Key Admin UI Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在 `Accounts` 页内完成 `api_key` 账号的前端后台管理能力，包括列表增强、账号类型入口切换、API Key 账号新增弹窗、模型映射编辑、推荐路径提示，以及为后续探测结果展示预留交互位置。

**Architecture:** 复用现有 `Accounts.tsx` 页面和 `Modal` 基础设施，不新增独立 Provider 页面。通过扩展 `frontend/src/types.ts`、`frontend/src/api.ts` 和 `frontend/src/pages/Accounts.tsx`，让前端能够识别 `api_key` 账号、渲染新增字段，并根据账号类型切换不同表单。模型映射采用表格式编辑，而不是 JSON 文本框；`recommended_path` 作为只读策略提示来自后端列表返回。

**Tech Stack:** React + TypeScript, existing page-level state in `frontend/src/pages/Accounts.tsx`, existing `Modal` component, existing `api.ts` request layer

---

## File Structure

**Modify:** `frontend/src/types.ts`
用途：扩展 `AccountRow`，新增 `api_key` 账号相关字段；新增 `CreateAPIKeyAccountRequest` 类型；为能力配置和模型映射定义轻量类型。

**Modify:** `frontend/src/api.ts`
用途：增加 `createAPIKeyAccount()` 封装，必要时保留现有 `addAccount()` 和 `addATAccount()` 不受影响。

**Modify:** `frontend/src/pages/Accounts.tsx`
用途：作为主实现文件，完成以下能力：
- 顶部“添加账号”入口改为多类型入口
- 账号列表增加 `type/base_url/recommended_path/能力/映射数`
- API Key 账号新增弹窗
- 模型映射表格式编辑
- 推荐路径提示
- 为探测结果展示预留版位

**Create:** `frontend/src/components/APIKeyAccountForm.tsx`
用途：将 `api_key` 账号弹窗表单从 `Accounts.tsx` 拆出，避免该页面继续膨胀。负责基础信息、能力勾选、模型映射、推荐提示和预留探测区展示。

**Test:** `frontend/src/pages/Accounts.test.tsx`
用途：覆盖账号类型入口切换、列表字段渲染、API Key 弹窗默认值与最小提交行为。

### Task 1: 扩展前端类型与 API 封装，承载 api_key 账号数据

**Files:**
- Modify: `frontend/src/types.ts`
- Modify: `frontend/src/api.ts`
- Test: `frontend/src/pages/Accounts.test.tsx`

- [ ] **Step 1: 写失败测试，验证 `AccountRow` 能渲染 api_key 字段**

```tsx
it('renders api_key account metadata from typed account row', () => {
  const account: AccountRow = {
    id: 1,
    name: 'provider-a',
    email: '',
    plan_type: '',
    status: 'active',
    proxy_url: 'http://127.0.0.1:7890',
    created_at: '2026-04-09T00:00:00Z',
    updated_at: '2026-04-09T00:00:00Z',
    type: 'api_key',
    base_url: 'https://provider.example.com/v1',
    recommended_path: '/v1/responses',
    capabilities: { chat_completions: false, responses: true },
    model_mapping_count: 1,
    allow_unmapped_model_passthrough: false,
  }

  expect(account.type).toBe('api_key')
  expect(account.recommended_path).toBe('/v1/responses')
  expect(account.capabilities?.responses).toBe(true)
})
```

- [ ] **Step 2: 运行测试，确认当前失败**

Run: `npm test -- Accounts --runInBand`
Expected: FAIL，提示 `AccountRow` 缺少 `type/base_url/recommended_path/capabilities/model_mapping_count` 等字段。

- [ ] **Step 3: 扩展 `AccountRow` 与新增 API Key 请求类型**

```ts
export interface AccountCapabilities {
  chat_completions?: boolean
  responses?: boolean
}

export interface AccountCapabilityProbe {
  probed_at?: ISODateString
  chat_completions?: boolean
  responses?: boolean
  chat_message?: string
  responses_message?: string
}

export interface AccountRow {
  id: number
  name: string
  email: string
  plan_type: string
  status: AccountStatus
  type?: string
  base_url?: string
  recommended_path?: string
  capabilities?: AccountCapabilities
  capabilities_probe?: AccountCapabilityProbe
  model_mapping_count?: number
  allow_unmapped_model_passthrough?: boolean
  // ... existing fields unchanged
}

export interface CreateAPIKeyAccountRequest {
  name?: string
  type: 'api_key'
  access_token: string
  base_url: string
  proxy_url: string
  capabilities: Required<AccountCapabilities>
  model_mapping: Record<string, string>
  allow_unmapped_model_passthrough: boolean
}
```

- [ ] **Step 4: 在 `api.ts` 中增加 API Key 创建封装**

```ts
createAPIKeyAccount: (data: CreateAPIKeyAccountRequest) =>
  request<CreateAccountResponse>('/accounts', {
    method: 'POST',
    body: JSON.stringify(data),
  }),
```

- [ ] **Step 5: 重新运行测试，确认通过**

Run: `npm test -- Accounts --runInBand`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add frontend/src/types.ts frontend/src/api.ts frontend/src/pages/Accounts.test.tsx
git commit -m "feat(frontend): add api key account types and api client"
```

### Task 2: 在 Accounts 页列表中展示 api_key 账号核心字段

**Files:**
- Modify: `frontend/src/pages/Accounts.tsx`
- Test: `frontend/src/pages/Accounts.test.tsx`

- [ ] **Step 1: 写失败测试，验证列表展示 `type/base_url/recommended_path`**

```tsx
it('shows type, base url and recommended path for api_key accounts', async () => {
  mockGetAccounts.mockResolvedValue({
    accounts: [{
      id: 1,
      name: 'provider-a',
      email: '',
      plan_type: '',
      status: 'active',
      proxy_url: 'http://127.0.0.1:7890',
      created_at: '2026-04-09T00:00:00Z',
      updated_at: '2026-04-09T00:00:00Z',
      type: 'api_key',
      base_url: 'https://provider.example.com/v1',
      recommended_path: '/v1/responses',
      capabilities: { responses: true, chat_completions: false },
      model_mapping_count: 2,
    }],
  })

  render(<Accounts />)

  expect(await screen.findByText('api_key')).toBeInTheDocument()
  expect(screen.getByText('https://provider.example.com/v1')).toBeInTheDocument()
  expect(screen.getByText('/v1/responses')).toBeInTheDocument()
})
```

- [ ] **Step 2: 运行测试，确认当前失败**

Run: `npm test -- Accounts --runInBand`
Expected: FAIL，因为列表中还没有这些列。

- [ ] **Step 3: 在列表中新增列与标签渲染**

```tsx
<TableHead>类型</TableHead>
<TableHead>Base URL</TableHead>
<TableHead>推荐路径</TableHead>
<TableHead>能力</TableHead>
<TableHead>映射数</TableHead>
```

```tsx
<TableCell>{account.type ?? 'oauth'}</TableCell>
<TableCell>{account.base_url || '-'}</TableCell>
<TableCell>{account.recommended_path || '-'}</TableCell>
<TableCell>
  <div className="flex gap-2 flex-wrap">
    {account.capabilities?.responses ? <Badge>responses</Badge> : null}
    {account.capabilities?.chat_completions ? <Badge>chat</Badge> : null}
  </div>
</TableCell>
<TableCell>{account.model_mapping_count ?? 0}</TableCell>
```

- [ ] **Step 4: 重新运行测试，确认通过**

Run: `npm test -- Accounts --runInBand`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add frontend/src/pages/Accounts.tsx frontend/src/pages/Accounts.test.tsx
git commit -m "feat(frontend): show api key account metadata in accounts list"
```

### Task 3: 将“添加账号”入口改为多类型入口

**Files:**
- Modify: `frontend/src/pages/Accounts.tsx`
- Test: `frontend/src/pages/Accounts.test.tsx`

- [ ] **Step 1: 写失败测试，验证可切换到 API Key 添加模式**

```tsx
it('switches add account modal into api_key mode', async () => {
  render(<Accounts />)

  await user.click(screen.getByRole('button', { name: '添加账号' }))
  await user.click(screen.getByText('API Key / OpenAI-Compatible'))

  expect(screen.getByText('API Key 账号配置')).toBeInTheDocument()
  expect(screen.getByLabelText('Base URL')).toBeInTheDocument()
})
```

- [ ] **Step 2: 运行测试，确认当前失败**

Run: `npm test -- Accounts --runInBand`
Expected: FAIL，因为当前只有 RT/AT/OAuth 的添加模式。

- [ ] **Step 3: 增加新增入口状态与类型切换**

```tsx
type AddMethod = 'rt' | 'at' | 'oauth' | 'api_key'
```

```tsx
<Button onClick={() => setShowAdd(true)}>添加账号</Button>
<div>
  <button onClick={() => setAddMethod('rt')}>OAuth / Refresh Token</button>
  <button onClick={() => setAddMethod('api_key')}>API Key / OpenAI-Compatible</button>
</div>
```

- [ ] **Step 4: 重新运行测试，确认通过**

Run: `npm test -- Accounts --runInBand`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add frontend/src/pages/Accounts.tsx frontend/src/pages/Accounts.test.tsx
git commit -m "feat(frontend): add api key entry to account creation flow"
```

### Task 4: 抽出 API Key 账号弹窗表单组件

**Files:**
- Create: `frontend/src/components/APIKeyAccountForm.tsx`
- Modify: `frontend/src/pages/Accounts.tsx`
- Test: `frontend/src/pages/Accounts.test.tsx`

- [ ] **Step 1: 写失败测试，验证 API Key 表单默认值**

```tsx
it('defaults api_key form to responses enabled and chat disabled', async () => {
  render(<APIKeyAccountForm onSubmit={vi.fn()} submitting={false} />)

  expect(screen.getByLabelText('Responses')).toBeChecked()
  expect(screen.getByLabelText('Chat Completions')).not.toBeChecked()
  expect(screen.getByText('推荐优先使用 /v1/responses')).toBeInTheDocument()
})
```

- [ ] **Step 2: 运行测试，确认当前失败**

Run: `npm test -- Accounts --runInBand`
Expected: FAIL，因为组件不存在。

- [ ] **Step 3: 新建 `APIKeyAccountForm.tsx`**

```tsx
export default function APIKeyAccountForm({ value, onChange, onSubmit, submitting }: Props) {
  return (
    <div className="space-y-6">
      <section>
        <Input aria-label="名称" ... />
        <Input aria-label="API Key" ... />
        <Input aria-label="Base URL" ... />
        <Input aria-label="代理 URL" ... />
      </section>

      <section>
        <label><input type="checkbox" checked={value.capabilities.responses} /> Responses</label>
        <label><input type="checkbox" checked={value.capabilities.chat_completions} /> Chat Completions</label>
        <p>推荐优先使用 /v1/responses</p>
      </section>

      <section>{/* model mapping table */}</section>
      <section>{/* probe placeholder */}</section>

      <Button onClick={onSubmit} disabled={submitting}>保存</Button>
    </div>
  )
}
```

- [ ] **Step 4: 在 `Accounts.tsx` 中接入该组件**

```tsx
{addMethod === 'api_key' ? (
  <APIKeyAccountForm
    value={apiKeyForm}
    onChange={setApiKeyForm}
    onSubmit={handleAddAPIKey}
    submitting={submitting}
  />
) : (...) }
```

- [ ] **Step 5: 重新运行测试，确认通过**

Run: `npm test -- Accounts --runInBand`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add frontend/src/components/APIKeyAccountForm.tsx frontend/src/pages/Accounts.tsx frontend/src/pages/Accounts.test.tsx
git commit -m "feat(frontend): add api key account form modal"
```

### Task 5: 实现模型映射表格式编辑与未映射透传开关

**Files:**
- Create: `frontend/src/components/APIKeyAccountForm.tsx`
- Modify: `frontend/src/pages/Accounts.tsx`
- Test: `frontend/src/pages/Accounts.test.tsx`

- [ ] **Step 1: 写失败测试，验证模型映射可增删并提交**

```tsx
it('edits model mapping rows in table format', async () => {
  render(<APIKeyAccountForm onSubmit={vi.fn()} submitting={false} />)

  await user.click(screen.getByText('添加一行'))
  const inputs = screen.getAllByRole('textbox')
  await user.type(inputs[0], 'gpt-5.4')
  await user.type(inputs[1], 'qwen3.5')

  expect(screen.getByDisplayValue('gpt-5.4')).toBeInTheDocument()
  expect(screen.getByDisplayValue('qwen3.5')).toBeInTheDocument()
})
```

- [ ] **Step 2: 运行测试，确认当前失败**

Run: `npm test -- Accounts --runInBand`
Expected: FAIL，因为模型映射表单尚未实现。

- [ ] **Step 3: 实现表格式模型映射编辑**

```tsx
{value.mappings.map((row, index) => (
  <div key={row.id} className="grid grid-cols-[1fr_1fr_auto] gap-3">
    <Input value={row.sourceModel} onChange={...} placeholder="下游模型名" />
    <Input value={row.targetModel} onChange={...} placeholder="上游模型名" />
    <Button variant="ghost" onClick={() => removeRow(index)}>删除</Button>
  </div>
))}
<Button variant="outline" onClick={addRow}>添加一行</Button>
```

```tsx
<label>
  <input
    type="checkbox"
    checked={value.allow_unmapped_model_passthrough}
    onChange={...}
  />
  允许未映射模型透传
</label>
```

- [ ] **Step 4: 重新运行测试，确认通过**

Run: `npm test -- Accounts --runInBand`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add frontend/src/components/APIKeyAccountForm.tsx frontend/src/pages/Accounts.tsx frontend/src/pages/Accounts.test.tsx
git commit -m "feat(frontend): add api key model mapping editor"
```

### Task 6: 接入 API Key 账号提交与推荐路径提示

**Files:**
- Modify: `frontend/src/pages/Accounts.tsx`
- Modify: `frontend/src/api.ts`
- Test: `frontend/src/pages/Accounts.test.tsx`

- [ ] **Step 1: 写失败测试，验证提交 payload 使用 `type=api_key` 和推荐策略提示可见**

```tsx
it('submits api_key account payload through dedicated api method', async () => {
  mockCreateAPIKeyAccount.mockResolvedValue({ id: 1, message: 'API Key 账号已添加' })
  render(<Accounts />)

  await openAPIKeyModal(user)
  await user.type(screen.getByLabelText('名称'), 'provider-a')
  await user.type(screen.getByLabelText('API Key'), 'sk-test')
  await user.type(screen.getByLabelText('Base URL'), 'https://provider.example.com/v1')
  await user.click(screen.getByRole('button', { name: '保存' }))

  expect(mockCreateAPIKeyAccount).toHaveBeenCalledWith(expect.objectContaining({
    type: 'api_key',
    base_url: 'https://provider.example.com/v1',
  }))
  expect(screen.getByText('推荐优先使用 /v1/responses')).toBeInTheDocument()
})
```

- [ ] **Step 2: 运行测试，确认当前失败**

Run: `npm test -- Accounts --runInBand`
Expected: FAIL，因为 `Accounts.tsx` 还未调用专用 API。

- [ ] **Step 3: 实现 `handleAddAPIKey()`**

```tsx
const handleAddAPIKey = async () => {
  setSubmitting(true)
  try {
    await api.createAPIKeyAccount({
      type: 'api_key',
      name: apiKeyForm.name,
      access_token: apiKeyForm.access_token,
      base_url: apiKeyForm.base_url,
      proxy_url: apiKeyForm.proxy_url,
      capabilities: apiKeyForm.capabilities,
      model_mapping: mappingRowsToObject(apiKeyForm.mappings),
      allow_unmapped_model_passthrough: apiKeyForm.allow_unmapped_model_passthrough,
    })
    showToast(t('accounts.addSuccess'))
    setShowAdd(false)
    resetAPIKeyForm()
    void reload()
  } catch (error) {
    showToast(t('accounts.addFailed', { error: getErrorMessage(error) }), 'error')
  } finally {
    setSubmitting(false)
  }
}
```

- [ ] **Step 4: 重新运行测试，确认通过**

Run: `npm test -- Accounts --runInBand`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add frontend/src/api.ts frontend/src/pages/Accounts.tsx frontend/src/pages/Accounts.test.tsx
git commit -m "feat(frontend): submit api key accounts from accounts page"
```

### Task 7: 为探测结果区块预留显示并维持布局完整

**Files:**
- Create: `frontend/src/components/APIKeyAccountForm.tsx`
- Modify: `frontend/src/pages/Accounts.tsx`
- Test: `frontend/src/pages/Accounts.test.tsx`

- [ ] **Step 1: 写失败测试，验证探测结果占位区存在**

```tsx
it('shows probe result section with advisory copy', async () => {
  render(<APIKeyAccountForm onSubmit={vi.fn()} submitting={false} />)

  expect(screen.getByText('探测结果')).toBeInTheDocument()
  expect(screen.getByText('探测结果仅供参考，不会自动覆盖当前配置')).toBeInTheDocument()
  expect(screen.getByRole('button', { name: '重新探测' })).toBeInTheDocument()
})
```

- [ ] **Step 2: 运行测试，确认当前失败**

Run: `npm test -- Accounts --runInBand`
Expected: FAIL，因为探测结果区块还不存在。

- [ ] **Step 3: 增加探测结果只读区块**

```tsx
<section className="rounded-xl border border-border/60 p-4">
  <h4>探测结果</h4>
  <p>探测结果仅供参考，不会自动覆盖当前配置</p>
  <div className="grid gap-2">
    <span>Chat Completions: 未探测</span>
    <span>Responses: 未探测</span>
    <span>最近探测时间: -</span>
  </div>
  <Button variant="outline" disabled>重新探测</Button>
</section>
```

- [ ] **Step 4: 重新运行测试，确认通过**

Run: `npm test -- Accounts --runInBand`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add frontend/src/components/APIKeyAccountForm.tsx frontend/src/pages/Accounts.tsx frontend/src/pages/Accounts.test.tsx
git commit -m "feat(frontend): add api key probe advisory section"
```

### Task 8: 计划范围回归与文案一致性检查

**Files:**
- Modify: `README.md`
- Modify: `frontend/src/pages/Accounts.tsx`
- Modify: `frontend/src/types.ts`
- Modify: `frontend/src/api.ts`
- Create: `frontend/src/components/APIKeyAccountForm.tsx`
- Test: `frontend/src/pages/Accounts.test.tsx`

- [ ] **Step 1: 运行本计划的最小前端测试集合**

Run: `npm test -- Accounts --runInBand`
Expected: PASS

- [ ] **Step 2: 检查推荐路径文案前后一致**

Run: `grep -Rni "/v1/responses\|推荐优先使用" frontend/src/pages/Accounts.tsx frontend/src/components/APIKeyAccountForm.tsx README.md`
Expected: 仅出现一致文案，不出现互相冲突描述。

- [ ] **Step 3: 检查计划中无占位词**

Run: `grep -n "TODO\|TBD\|implement later\|fill in details" docs/superpowers/plans/2026-04-09-apikey-admin-ui-implementation-plan.md`
Expected: no output

- [ ] **Step 4: Commit**

```bash
git add README.md frontend/src/types.ts frontend/src/api.ts frontend/src/pages/Accounts.tsx frontend/src/components/APIKeyAccountForm.tsx frontend/src/pages/Accounts.test.tsx docs/superpowers/plans/2026-04-09-apikey-admin-ui-implementation-plan.md
git commit -m "docs: finalize api key admin ui plan"
```
