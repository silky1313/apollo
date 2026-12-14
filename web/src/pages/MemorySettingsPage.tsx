import { useCallback, useEffect, useState } from 'react'
import { fetchUserMemories } from '../api'
import type { UserMemory } from '../types'

function errorMessage(error: unknown, fallback: string): string {
  return error instanceof Error && error.message ? error.message : fallback
}

export function MemorySettingsPage() {
  const [memories, setMemories] = useState<UserMemory[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    setError('')
    try {
      setMemories(await fetchUserMemories())
    } catch (err) {
      setError(errorMessage(err, '加载观影偏好失败'))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  return (
    <div className="mx-auto w-full max-w-5xl p-4 sm:p-6">
      <h1 className="text-2xl font-bold">观影偏好</h1>
      <p className="mt-1 text-sm text-[var(--text-secondary)]">长期偏好记忆，只读展示。</p>

      {loading && (
        <div className="flex items-center gap-2 py-12 text-[var(--text-secondary)]">
          <div className="h-4 w-4 animate-spin rounded-full border-2 border-[var(--accent)] border-t-transparent" />
          加载中...
        </div>
      )}

      {!loading && error && (
        <div className="mt-4 flex flex-wrap items-center justify-between gap-3 rounded-lg border border-red-500/20 bg-red-500/10 px-4 py-3 text-sm text-red-400">
          <span>{error}</span>
          <button type="button" onClick={() => void load()} className="shrink-0 font-medium hover:underline">
            重试
          </button>
        </div>
      )}

      {!loading && !error && memories.length === 0 && (
        <div className="mt-4 rounded-2xl border border-black/5 bg-[var(--bg-secondary)] py-16 text-center text-[var(--text-secondary)]">
          <div className="text-sm">暂无观影偏好</div>
        </div>
      )}

      {!loading && !error && memories.length > 0 && (
        <ul className="mt-4 space-y-3">
          {memories.map((item) => (
            <li key={item.topic} className="rounded-2xl border border-black/5 bg-[var(--bg-secondary)] px-4 py-3 shadow-sm sm:px-5">
              <div className="font-mono text-xs text-[var(--text-secondary)]">{item.topic}</div>
              <div className="mt-1 text-sm leading-relaxed">{item.content}</div>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
