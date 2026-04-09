import React from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { api } from '../api'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import Accounts from './Accounts'
import { useEffect, useState } from 'react'
import i18n from 'i18next'
import { initReactI18next } from 'react-i18next'

// Initialize i18n for tests
i18n.use(initReactI18next).init({
  lng: 'zh',
  fallbackLng: 'zh',
  ns: ['translation'],
  defaultNS: 'translation',
  resources: {
    zh: {
      translation: {
        accounts: {
          title: '账号管理',
          description: '管理 Codex 反代账号',
          addAccount: '添加账号',
          addMethodRT: 'Refresh Token',
          addMethodAT: 'Access Token',
          addMethodOAuth: 'OAuth',
          addMethodAPIKey: 'API Key',
          nameLabel: '名称',
          namePlaceholder: '供应商名称',
          apiKeyLabel: 'API Key',
          baseUrlLabel: 'Base URL',
          proxyUrlLabel: '代理 URL',
          proxyUrlPlaceholder: '',
          capabilitiesLabel: '接口能力',
          capabilityResponses: 'Responses',
          capabilityChatCompletions: 'Chat Completions',
          capabilitiesRecommendation: '推荐优先使用 /v1/responses',
          modelMappingLabel: '模型映射',
          addMappingRow: '添加一行',
          allowUnmappedPassthrough: '允许未映射模型透传',
        },
        common: {
          refresh: '刷新',
          cancel: '取消',
          submit: '提交',
          adding: '添加中...',
        },
      },
    },
    en: {
      translation: {
        accounts: {
          title: 'Accounts',
          description: 'Manage Codex accounts',
          addAccount: 'Add Account',
          addMethodRT: 'Refresh Token',
          addMethodAT: 'Access Token',
          addMethodOAuth: 'OAuth',
          addMethodAPIKey: 'API Key',
          nameLabel: 'Name',
          namePlaceholder: 'Provider name',
          apiKeyLabel: 'API Key',
          baseUrlLabel: 'Base URL',
          proxyUrlLabel: 'Proxy URL',
          proxyUrlPlaceholder: '',
          capabilitiesLabel: 'Capabilities',
          capabilityResponses: 'Responses',
          capabilityChatCompletions: 'Chat Completions',
          capabilitiesRecommendation: 'Recommend using /v1/responses first',
          modelMappingLabel: 'Model Mapping',
          addMappingRow: 'Add Row',
          allowUnmappedPassthrough: 'Allow unmapped model passthrough',
        },
        common: {
          refresh: 'Refresh',
          cancel: 'Cancel',
          submit: 'Submit',
          adding: 'Adding...',
        },
      },
    },
  },
})

vi.mock('../api', async () => {
  const actual = await vi.importActual<typeof import('../api')>('../api')
  return {
    ...actual,
    api: {
      ...actual.api,
      getAccounts: vi.fn().mockResolvedValue({ accounts: [] }),
    },
    getAdminKey: vi.fn().mockReturnValue('admin-test-key'),
  }
})

vi.mock('../hooks/useDataLoader', () => ({
  useDataLoader: ({ initialData, load }: { initialData: unknown; load: () => Promise<unknown> }) => {
    const [data, setData] = useState(initialData)
    useEffect(() => {
      void load().then(setData)
    }, [load])
    return {
      data,
      loading: false,
      error: null,
      reload: vi.fn(),
      reloadSilently: vi.fn(),
    }
  },
}))

vi.mock('../hooks/useConfirmDialog', () => ({
  useConfirmDialog: () => ({
    confirm: vi.fn(),
    confirmDialog: null,
  }),
}))

vi.mock('../hooks/useToast', () => ({
  useToast: () => ({
    toast: null,
    showToast: vi.fn(),
  }),
}))

describe('Accounts api_key support', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('creates api_key account through dedicated api method', async () => {
    const storage = new Map<string, string>()
    vi.stubGlobal('localStorage', {
      getItem: (key: string) => storage.get(key) ?? null,
      setItem: (key: string, value: string) => {
        storage.set(key, value)
      },
      removeItem: (key: string) => {
        storage.delete(key)
      },
      clear: () => {
        storage.clear()
      },
    })

    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      json: async () => ({ id: 1, message: 'API Key 账号已添加' }),
    })
    vi.stubGlobal('fetch', fetchMock)
    localStorage.setItem('admin_key', 'admin-test-key')

    const payload = {
      type: 'api_key' as const,
      name: 'provider-a',
      access_token: 'sk-test',
      base_url: 'https://provider.example.com/v1',
      proxy_url: 'http://127.0.0.1:7890',
      capabilities: {
        chat_completions: false,
        responses: true,
      },
      model_mapping: {
        'gpt-5.4': 'qwen3.5',
      },
      allow_unmapped_model_passthrough: false,
    }

    const result = await api.createAPIKeyAccount(payload)

    expect(result.id).toBe(1)
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/admin/accounts',
      expect.objectContaining({
        method: 'POST',
        headers: expect.any(Headers),
        body: JSON.stringify(payload),
      }),
    )
  })

  it('shows type, base url and recommended path for api_key accounts', async () => {
    vi.mocked(api.getAccounts).mockResolvedValueOnce({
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
    expect(await screen.findByText('https://provider.example.com/v1')).toBeInTheDocument()
    expect(await screen.findByText('/v1/responses')).toBeInTheDocument()
  })

  it('switches add account modal into api_key mode', async () => {
    const user = userEvent.setup()
    render(<Accounts />)

    // Click the "添加账号" button
    await user.click(screen.getAllByRole("button", { name: /添加账号/i })[0])
    // Click the "API Key" tab
    await user.click(screen.getByText(/API Key/i))

    expect(screen.getByLabelText(/Base URL/i)).toBeInTheDocument()
    expect(screen.getByText(/推荐优先使用/i)).toBeInTheDocument()
  })
})
