import React from 'react'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import APIKeyAccountForm from './APIKeyAccountForm'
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
          capabilityProbeLabel: '接口探测',
          reprobeButton: '重新探测',
          probeSuccess: '正常',
          probeFailed: '失败',
          probeDisclaimer: '探测结果仅供参考，请手动选择所需的上游接口能力',
          probing: '探测中...',
        },
        common: {
          refresh: '刷新',
          cancel: '取消',
          submit: '提交',
          adding: '添加中...',
        },
      },
    },
  },
})

describe('APIKeyAccountForm', () => {
  it('defaults api_key form to responses enabled and chat disabled', () => {
    render(
      <APIKeyAccountForm
        value={{
          name: '',
          access_token: '',
          base_url: '',
          proxy_url: '',
          capabilities: {
            chat_completions: false,
            responses: true,
          },
          mappings: [{ id: 'row-1', sourceModel: '', targetModel: '' }],
          allow_unmapped_model_passthrough: false,
        }}
        onChange={() => {}}
        onSubmit={() => {}}
        submitting={false}
      />,
    )

    expect(screen.getByLabelText('Responses')).toBeChecked()
    expect(screen.getByLabelText('Chat Completions')).not.toBeChecked()
    expect(screen.getByText('推荐优先使用 /v1/responses')).toBeInTheDocument()
  })

  it('renders model mapping editor and passthrough toggle', async () => {
    const user = userEvent.setup()
    const handleChange = vi.fn()

    render(
      <APIKeyAccountForm
        value={{
          name: '',
          access_token: '',
          base_url: '',
          proxy_url: '',
          capabilities: {
            chat_completions: false,
            responses: true,
          },
          mappings: [{ id: 'row-1', sourceModel: 'gpt-5.4', targetModel: 'qwen3.5' }],
          allow_unmapped_model_passthrough: false,
        }}
        onChange={handleChange}
        onSubmit={() => {}}
        submitting={false}
      />,
    )

    expect(screen.getByDisplayValue('gpt-5.4')).toBeInTheDocument()
    expect(screen.getByDisplayValue('qwen3.5')).toBeInTheDocument()
    expect(screen.getByLabelText('允许未映射模型透传')).not.toBeChecked()

    await user.click(screen.getByRole('button', { name: '添加一行' }))
    expect(handleChange).toHaveBeenCalled()
  })

  it('shows probing state when probe button is clicked', async () => {
    const user = userEvent.setup()
    const handleProbe = vi.fn().mockResolvedValue({
      responses: true,
      chat_completions: false,
      responsesMessage: '',
      chatMessage: '404 Not Found',
    })

    render(
      <APIKeyAccountForm
        value={{
          name: 'test',
          access_token: 'sk-test',
          base_url: 'https://test.example.com/v1',
          proxy_url: '',
          capabilities: {
            chat_completions: false,
            responses: false,
          },
          mappings: [{ id: 'row-1', sourceModel: '', targetModel: '' }],
          allow_unmapped_model_passthrough: false,
        }}
        onChange={() => {}}
        onSubmit={() => {}}
        onProbe={handleProbe}
        submitting={false}
        probing={false}
      />,
    )

    await user.click(screen.getByRole('button', { name: /重新探测/i }))
    
    expect(handleProbe).toHaveBeenCalled()
  })
})
