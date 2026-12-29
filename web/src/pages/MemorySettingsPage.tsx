import { useCallback, useEffect, useState } from 'react'
import { fetchUserMemories } from '../api'
import { MemoryIcon } from '../components/Icons'
import type { UserMemory } from '../types'
import { useI18n } from '../i18n'

function errorMessage(error: unknown, fallback: string): string {
  return error instanceof Error && error.message ? error.message : fallback
}

export function MemorySettingsPage() {
  const { t } = useI18n()
  const [memories, setMemories] = useState<UserMemory[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    setError('')
    try {
      setMemories(await fetchUserMemories())
    } catch (err) {
      setError(errorMessage(err, t('api.loadMemoriesFailed')))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  return (
    <div className="mx-auto w-full max-w-[780px] px-6 py-8 sm:px-12 sm:py-10">
      <div className="mb-8 flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="text-[26px] font-semibold tracking-[-0.02em] text-[var(--text-primary)]">{t('settings.memoriesTitle')}</h1>
          <p className="mt-1 text-[13px] text-[var(--text-secondary)]">{t('settings.memoriesHint')}</p>
        </div>
        <span className="rounded-md border border-[var(--border-hairline)] bg-[var(--bg-subtle)] px-2.5 py-1 font-mono text-[11px] text-[var(--text-tertiary)]">
          {loading || error ? 'READ-ONLY' : `READ-ONLY · ${memories.length} TOPICS`}
        </span>
      </div>

      {loading && (
        <div className="flex items-center gap-2.5 py-14 text-[13px] text-[var(--text-secondary)]">
          <div className="h-4 w-4 animate-spin rounded-full border-[1.5px] border-[var(--border-strong)] border-t-[var(--text-primary)]" />
          {t('common.loading')}
        </div>
      )}

      {!loading && error && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-[10px] border border-red-500/20 bg-red-500/5 px-4 py-3 text-[13px] text-[var(--status-danger)]">
          <span>{error}</span>
          <button type="button" onClick={() => void load()} className="shrink-0 font-medium hover:underline">
            {t('common.retry')}
          </button>
        </div>
      )}

      {!loading && !error && memories.length === 0 && (
        <div className="flex flex-col items-center justify-center rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-subtle)] py-16 text-center">
          <MemoryIcon className="mb-3 h-7 w-7 text-[var(--text-tertiary)]" />
          <div className="text-[14px] font-medium text-[var(--text-secondary)]">{t('settings.memoriesEmpty')}</div>
        </div>
      )}

      {!loading && !error && memories.length > 0 && (
        <ul className="divide-y divide-[var(--border-hairline)] border-y border-[var(--border-hairline)]">
          {memories.map((item) => (
            <li key={item.topic} className="py-5">
              <div className="font-mono text-[12px] font-medium text-[var(--text-tertiary)]">{item.topic}</div>
              <div className="mt-1.5 whitespace-pre-wrap text-[14px] leading-[1.7] text-[var(--text-primary)]">
                {item.content}
              </div>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
