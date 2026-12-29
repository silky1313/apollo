import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { AnimatePresence, m } from 'motion/react'
import { searchVideos } from '../api'
import type { VideoSearchHit } from '../types'
import { formatSize } from '../utils/format'
import { playPath, videosPath } from '../utils/route'
import { CloseIcon, FilmIcon, FolderIcon, SearchIcon } from './Icons'
import { MODAL_TRANSITION, TAP_BUTTON, TAP_CARD } from './Motion'
import { useI18n } from '../i18n'

export function LibrarySearch() {
  const navigate = useNavigate()
  const { t } = useI18n()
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
      if ((event.metaKey || event.ctrlKey) && !event.altKey && event.key.toLowerCase() === 'k') {
        event.preventDefault()
        if (open) {
          close()
        } else {
          setOpen(true)
        }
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
            setError(t('library.searchFailed'))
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
      <m.button
        type="button"
        whileTap={TAP_BUTTON}
        onClick={() => setOpen(true)}
        className="flex h-[38px] w-64 items-center gap-2.5 rounded-[10px] border border-[var(--border-strong)] bg-[var(--bg-primary)] px-3 text-left text-[13px] text-[var(--text-tertiary)] transition-colors hover:border-[var(--text-tertiary)] hover:text-[var(--text-secondary)] sm:w-72"
      >
        <SearchIcon className="h-[15px] w-[15px] shrink-0 text-[var(--text-tertiary)]" />
        <span className="flex-1 truncate">{t('library.search')}</span>
        <kbd className="inline-flex items-center rounded-[5px] border border-[var(--border-hairline)] bg-[var(--bg-subtle)] px-1.5 py-0.5 font-mono text-[11px] leading-none text-[var(--text-tertiary)]">
          ⌘K
        </kbd>
      </m.button>

      <AnimatePresence>
        {open && (
          <m.div
            key="search-backdrop"
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.14 }}
            className="fixed inset-0 z-50 flex items-start justify-center bg-black/25 px-4 pt-[12vh] backdrop-blur-[2px]"
            onClick={close}
          >
            <m.div
              key="search-dialog"
              role="dialog"
              aria-modal="true"
              aria-label={t('library.searchAria')}
              initial={{ opacity: 0, scale: 0.96, y: -8 }}
              animate={{ opacity: 1, scale: 1, y: 0 }}
              exit={{ opacity: 0, scale: 0.97, y: -6 }}
              transition={MODAL_TRANSITION}
              className="w-full max-w-xl overflow-hidden rounded-xl border border-[var(--border-strong)] bg-[var(--bg-primary)] shadow-[0_12px_32px_-4px_rgba(0,0,0,0.08)]"
              onClick={(event) => event.stopPropagation()}
            >
              <div className="flex items-center gap-2.5 border-b border-[var(--border-hairline)] px-4">
                <SearchIcon className="h-4 w-4 shrink-0 text-[var(--text-tertiary)]" />
                <input
                  autoFocus
                  value={query}
                  onChange={(event) => setQuery(event.target.value)}
                  placeholder={t('library.search')}
                  className="h-12 min-w-0 flex-1 bg-transparent text-[14px] text-[var(--text-primary)] outline-none placeholder:text-[var(--text-tertiary)]"
                />
                {query && (
                  <button
                    type="button"
                    onClick={() => setQuery('')}
                    aria-label={t('library.searchClear')}
                    className="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-md text-[var(--text-tertiary)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
                  >
                    <CloseIcon className="h-3.5 w-3.5" />
                  </button>
                )}
                <button
                  type="button"
                  onClick={close}
                  aria-label={t('library.searchClose')}
                  className="shrink-0 rounded-[5px] border border-[var(--border-hairline)] bg-[var(--bg-subtle)] px-1.5 py-1 font-mono text-[10px] leading-none text-[var(--text-tertiary)] transition-colors hover:border-[var(--border-strong)] hover:text-[var(--text-secondary)]"
                >
                  ESC
                </button>
              </div>

              <div className="max-h-80 overflow-y-auto">
                {!loading && !error && !keyword && (
                  <div className="px-4 py-8 text-center text-[13px] text-[var(--text-tertiary)]">
                    {t('library.searchHint')}
                  </div>
                )}
                {loading && (
                  <div className="flex items-center gap-2.5 px-4 py-6 text-[13px] text-[var(--text-tertiary)]">
                    <div className="h-3.5 w-3.5 animate-spin rounded-full border-[1.5px] border-[var(--border-strong)] border-t-[var(--text-primary)]" />
                    <span>{t('library.searching')}</span>
                  </div>
                )}
                {error && <div className="px-4 py-6 text-[13px] text-[var(--status-danger)]">{error}</div>}
                {!loading && !error && keyword && hits.length === 0 && (
                  <div className="px-4 py-8 text-center text-[13px] text-[var(--text-secondary)]">{t('library.searchEmpty')}</div>
                )}
                {!loading && !error && hits.length > 0 && (
                  <ul className="p-1.5">
                    {hits.map((hit) => (
                      <li key={`${hit.collectionName}/${hit.path}`}>
                        <m.button
                          type="button"
                          whileTap={TAP_CARD}
                          onClick={() => openHit(hit)}
                          className="group flex w-full items-center gap-3 rounded-lg px-3 py-2.5 text-left transition-colors hover:bg-[var(--bg-hover)]"
                        >
                          {hit.isDir ? (
                            <FolderIcon className="h-[16px] w-[16px] shrink-0 text-[var(--text-secondary)]" />
                          ) : (
                            <FilmIcon className="h-[16px] w-[16px] shrink-0 text-[var(--text-secondary)] transition-colors group-hover:text-[var(--text-primary)]" />
                          )}
                          <span className="min-w-0 flex-1">
                            <span className="block truncate text-[14px] text-[var(--text-primary)]">{hit.name}</span>
                            <span className="mt-0.5 block truncate font-mono text-[11px] text-[var(--text-tertiary)]">
                              {hit.collectionName} / {hit.path}
                            </span>
                          </span>
                          <span className="shrink-0 font-mono text-[12px] tabular-nums text-[var(--text-tertiary)]">
                            {hit.isDir ? '—' : formatSize(hit.size)}
                          </span>
                        </m.button>
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            </m.div>
          </m.div>
        )}
      </AnimatePresence>
    </div>
  )
}
