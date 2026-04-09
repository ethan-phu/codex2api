import '@testing-library/jest-dom'
import i18n from 'i18next'
import { initReactI18next } from 'react-i18next'

i18n
  .use(initReactI18next)
  .init({
    lng: 'zh',
    fallbackLng: 'zh',
    ns: ['translation'],
    defaultNS: 'translation',
    resources: {
      zh: {
        translation: {
          accounts: {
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
        },
      },
      en: {
        translation: {
          accounts: {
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
        },
      },
    },
  })

const storage = new Map<string, string>()

Object.defineProperty(globalThis, 'localStorage', {
  value: {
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
  },
  configurable: true,
})
