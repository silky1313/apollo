import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { searchVideos } from '../api'
import type { VideoSearchHit } from '../types'
import { formatSize } from '../utils/format'
import { playPath, videosPath } from '../utils/route'

export function LibrarySearch() {
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const [hits, setHits] = useState<VideoSearchHit[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')

  const close = () => {
    setOpen(false)
    setQuery('')
    setHits([])
    setLoading(false)
    setError('')
  }

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        close()
        return
      }
      if (event.key !== '/' || event.metaKey || event.ctrlKey || event.altKey || open) return
      const target = event.target
      if (target instanceof HTMLElement) {
        const tag = target.tagName
        if (tag === 'INPUT' || tag === 'TEXTAREA' || target.isContentEditable) return
      }
      event.preventDefault()
      setOpen(true)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [open])

  useEffect(() => {
    if (!open) return
    const keyword = query.trim()
    if (!keyword) {
      setHits([])
      setLoading(false)
      setError('')
      return
    }
    let cancelled = false
    setLoading(true)
    setError('')
    const timer = window.setTimeout(() => {
      searchVideos(keyword)
        .then((data) => {
          if (!cancelled) setHits(data)
        })
        .catch(() => {
          if (!cancelled) {
            setHits([])
            setError('搜索失败')
          }
        })
        .finally(() => {
          if (!cancelled) setLoading(false)
        })
    }, 300)
    return () => {
      cancelled = true
      window.clearTimeout(timer)
    }
  }, [open, query])

  const openHit = (hit: VideoSearchHit) => {
    close()
    if (hit.isDir) {
      navigate(videosPath(hit.collectionName, hit.path))
      return
    }
    navigate(playPath(hit.collectionName, hit.path))
  }

  const keyword = query.trim()

  return (
    <div className="relative shrink-0">
      <button
        type="button"
        onClick={() => setOpen(true)}
        className="flex w-56 items-center gap-2 rounded-xl border border-black/10 bg-[var(--bg-secondary)] px-3 py-2 text-left text-sm text-[var(--text-secondary)] transition-colors hover:border-[var(--accent)]"
      >
        <span aria-hidden>⌕</span>
        <span className="flex-1">搜索片库</span>
        <kbd className="rounded-md bg-[var(--bg-tertiary)] px-1.5 py-0.5 text-xs">/</kbd>
      </button>
      {open && (
        <div className="fixed inset-0 z-50 flex items-start justify-center bg-black/40 px-4 pt-[12vh]" onClick={close}>
          <div
            role="dialog"
            aria-modal="true"
            aria-label="搜索片库"
            className="w-full max-w-xl overflow-hidden rounded-2xl border border-black/10 bg-[var(--bg-secondary)] shadow-xl"
            onClick={(event) => event.stopPropagation()}
          >
            <input
              autoFocus
              value={query}
              onChange={(event) => setQuery(event.target.value)}
              placeholder="搜索片库"
              className="w-full border-b border-black/5 bg-transparent px-4 py-3 text-sm outline-none"
            />
            <div className="max-h-80 overflow-y-auto">
              {loading && <div className="px-4 py-6 text-sm text-[var(--text-secondary)]">搜索中...</div>}
              {error && <div className="px-4 py-6 text-sm text-red-400">{error}</div>}
              {!loading && !error && keyword && hits.length === 0 && (
                <div className="px-4 py-6 text-sm text-[var(--text-secondary)]">没有匹配的影片</div>
              )}
              {!loading && !error && hits.length > 0 && (
                <ul>
                  {hits.map((hit) => (
                    <li key={`${hit.collectionName}/${hit.path}`}>
                      <button
                        type="button"
                        onClick={() => openHit(hit)}
                        className="flex w-full items-center gap-3 px-4 py-3 text-left hover:bg-[var(--bg-hover)]"
                      >
                        <span aria-hidden>{hit.isDir ? '📁' : '🎬'}</span>
                        <span className="min-w-0 flex-1">
                          <span className="block truncate text-sm">{hit.name}</span>
                          <span className="block truncate text-xs text-[var(--text-secondary)]">
                            {hit.collectionName} · {hit.path}
                          </span>
                        </span>
                        <span className="shrink-0 text-xs text-[var(--text-secondary)]">{formatSize(hit.size)}</span>
                      </button>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
