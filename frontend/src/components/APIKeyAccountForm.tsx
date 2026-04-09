import { Input } from '@/components/ui/input'
import { Button } from '@/components/ui/button'
import { useTranslation } from 'react-i18next'
import { Loader2 } from 'lucide-react'

type MappingRow = {
  id: string
  sourceModel: string
  targetModel: string
}

type ProbeResult = {
  responses: boolean
  chat_completions: boolean
  responsesMessage: string
  chatMessage: string
}

type Props = {
  value: {
    name: string
    access_token: string
    base_url: string
    proxy_url: string
    capabilities: {
      chat_completions: boolean
      responses: boolean
    }
    mappings: MappingRow[]
    allow_unmapped_model_passthrough: boolean
  }
  onChange: (value: Props['value']) => void
  onSubmit: () => void
  onProbe?: () => Promise<ProbeResult>
  submitting: boolean
  probing: boolean
  probeResult?: ProbeResult | null
}

export default function APIKeyAccountForm({ 
  value, 
  onChange, 
  submitting, 
  onProbe, 
  probing, 
  probeResult = null 
}: Props) {
  const { t } = useTranslation()
  const addRow = () => {
    onChange({
      ...value,
      mappings: [...value.mappings, { id: `row-${value.mappings.length + 1}`, sourceModel: '', targetModel: '' }],
    })
  }

  const updateMapping = (id: string, field: 'sourceModel' | 'targetModel', val: string) => {
    onChange({
      ...value,
      mappings: value.mappings.map((row) =>
        row.id === id ? { ...row, [field]: val } : row
      ),
    })
  }

  const handleProbe = async () => {
    if (!onProbe || !value.access_token || !value.base_url) return
    const result = await onProbe()
    // 自动勾选探测成功的能力
    onChange({
      ...value,
      capabilities: {
        responses: result.responses,
        chat_completions: result.chat_completions,
      },
    })
  }

  return (
    <div className="space-y-6">
      <section className="space-y-4">
        <div>
          <label className="block mb-2 text-sm font-semibold text-muted-foreground">{t('accounts.nameLabel')}</label>
          <Input
            aria-label="名称"
            value={value.name}
            onChange={(e) => onChange({ ...value, name: e.target.value })}
            placeholder={t('accounts.namePlaceholder')}
          />
        </div>
        <div>
          <label className="block mb-2 text-sm font-semibold text-muted-foreground">{t('accounts.apiKeyLabel')}</label>
          <Input
            type="password"
            aria-label="API Key"
            value={value.access_token}
            onChange={(e) => onChange({ ...value, access_token: e.target.value })}
            placeholder="sk-..."
          />
        </div>
        <div>
          <label className="block mb-2 text-sm font-semibold text-muted-foreground">{t('accounts.baseUrlLabel')}</label>
          <Input
            aria-label="Base URL"
            value={value.base_url}
            onChange={(e) => onChange({ ...value, base_url: e.target.value })}
            placeholder="https://api.openai.com/v1"
          />
        </div>
        <div>
          <label className="block mb-2 text-sm font-semibold text-muted-foreground">{t('accounts.proxyUrlLabel')}</label>
          <Input
            aria-label="代理 URL"
            value={value.proxy_url}
            onChange={(e) => onChange({ ...value, proxy_url: e.target.value })}
            placeholder={t('accounts.proxyUrlPlaceholder')}
          />
        </div>
      </section>

      <section className="space-y-3 rounded-xl border border-border bg-muted/20 p-4">
        <div className="text-sm font-semibold text-foreground">{t('accounts.capabilitiesLabel')}</div>
        <label className="flex items-center gap-2 text-sm">
          <input
            aria-label="Responses"
            type="checkbox"
            checked={value.capabilities.responses}
            onChange={(e) => onChange({ ...value, capabilities: { ...value.capabilities, responses: e.target.checked } })}
          />
          <span>{t('accounts.capabilityResponses')}</span>
        </label>
        <label className="flex items-center gap-2 text-sm">
          <input
            aria-label="Chat Completions"
            type="checkbox"
            checked={value.capabilities.chat_completions}
            onChange={(e) => onChange({ ...value, capabilities: { ...value.capabilities, chat_completions: e.target.checked } })}
          />
          <span>{t('accounts.capabilityChatCompletions')}</span>
        </label>
        <p className="text-xs text-muted-foreground">{t('accounts.capabilitiesRecommendation')}</p>
      </section>

      <section className="space-y-3 rounded-xl border border-border bg-muted/20 p-4">
        <div className="flex items-center justify-between">
          <div className="text-sm font-semibold text-foreground">{t('accounts.capabilityProbeLabel')}</div>
          <Button 
            type="button" 
            variant="outline" 
            size="sm"
            disabled={probing || !value.access_token || !value.base_url}
            onClick={handleProbe}
          >
            {probing ? (
              <>
                <Loader2 className="size-3.5 animate-spin mr-1.5" />
                {t('accounts.probing')}
              </>
            ) : (
              t('accounts.reprobeButton')
            )}
          </Button>
        </div>
        <div className="space-y-2">
          <div className="flex items-center justify-between text-sm">
            <div className="flex items-center gap-1.5">
              <span className={`size-2 rounded-full ${
                probeResult?.responses ? 'bg-emerald-500' : 'bg-gray-400'
              }`} />
              <span>Responses</span>
            </div>
            <span className="text-xs text-muted-foreground">
              {probeResult?.responses 
                ? t('accounts.probeSuccess') 
                : probeResult 
                  ? `${t('accounts.probeFailed')} · ${probeResult.responsesMessage}`
                  : ''}
            </span>
          </div>
          <div className="flex items-center justify-between text-sm">
            <div className="flex items-center gap-1.5">
              <span className={`size-2 rounded-full ${
                probeResult?.chat_completions ? 'bg-emerald-500' : 'bg-gray-400'
              }`} />
              <span>Chat Completions</span>
            </div>
            <span className="text-xs text-muted-foreground">
              {probeResult?.chat_completions 
                ? t('accounts.probeSuccess') 
                : probeResult 
                  ? `${t('accounts.probeFailed')} · ${probeResult.chatMessage}`
                  : ''}
            </span>
          </div>
        </div>
        <p className="text-xs text-muted-foreground">{t('accounts.probeDisclaimer')}</p>
      </section>

      <section className="space-y-3 rounded-xl border border-border bg-muted/20 p-4">
        <div className="text-sm font-semibold text-foreground">{t('accounts.modelMappingLabel')}</div>
        {value.mappings.map((row) => (
          <div key={row.id} className="grid grid-cols-2 gap-3">
            <Input
              aria-label={`source-${row.id}`}
              value={row.sourceModel}
              onChange={(e) => updateMapping(row.id, 'sourceModel', e.target.value)}
              placeholder="gpt-5.4"
            />
            <Input
              aria-label={`target-${row.id}`}
              value={row.targetModel}
              onChange={(e) => updateMapping(row.id, 'targetModel', e.target.value)}
              placeholder="qwen3.5"
            />
          </div>
        ))}
        <Button type="button" variant="outline" onClick={addRow}>{t('accounts.addMappingRow')}</Button>
        <label className="flex items-center gap-2 text-sm">
          <input
            aria-label="允许未映射模型透传"
            type="checkbox"
            checked={value.allow_unmapped_model_passthrough}
            onChange={(e) => onChange({ ...value, allow_unmapped_model_passthrough: e.target.checked })}
          />
          <span>{t('accounts.allowUnmappedPassthrough')}</span>
        </label>
      </section>
    </div>
  )
}
