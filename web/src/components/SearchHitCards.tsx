import { useNavigate } from 'react-router-dom'
import { m } from 'motion/react'
import type { VideoSearchHit } from '../types'
import { formatSize } from '../utils/format'
import { playPath, videosPath } from '../utils/route'
import { FilmIcon, FolderIcon, PlayTriangleIcon } from './Icons'
import { EASE_OUT, TAP_CARD } from './Motion'
import { useI18n } from '../i18n'

export function SearchHitCards({ hits }: { hits: VideoSearchHit[] }) {
  const navigate = useNavigate()
  const { t } = useI18n()
  if (hits.length === 0) return null

  const openHit = (hit: VideoSearchHit) => {
    if (hit.isDir) {
      navigate(videosPath(hit.collectionName, hit.path))
      return
    }
    navigate(playPath(hit.collectionName, hit.path))
  }

  return (
    <div className="space-y-2">
      {hits.map((hit, index) => (
        <m.button
          key={`${hit.collectionName}/${hit.path}`}
          type="button"
          initial={{ opacity: 0, y: 6 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.18, delay: Math.min(index, 6) * 0.03, ease: EASE_OUT }}
          whileHover={{ y: -1 }}
          whileTap={TAP_CARD}
          onClick={() => openHit(hit)}
          className="group flex w-full items-center gap-3.5 rounded-[10px] border border-[var(--border-hairline)] bg-[var(--bg-primary)] px-4 py-3.5 text-left transition-colors hover:border-[var(--border-strong)] hover:bg-[var(--bg-subtle)]"
        >
          <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-subtle)] text-[var(--text-secondary)] transition-colors group-hover:text-[var(--text-primary)]">
            {hit.isDir ? <FolderIcon className="h-[17px] w-[17px]" /> : <FilmIcon className="h-[17px] w-[17px]" />}
          </span>
          <span className="min-w-0 flex-1">
            <span className="block truncate text-[14px] font-medium text-[var(--text-primary)]">{hit.name}</span>
            <span className="mt-0.5 block truncate font-mono text-[11px] text-[var(--text-tertiary)]">
              {hit.collectionName} · {hit.path}
              {!hit.isDir ? ` · ${formatSize(hit.size)}` : ''}
            </span>
          </span>
          {hit.isDir ? (
            <span className="shrink-0 rounded-md border border-[var(--border-hairline)] bg-[var(--bg-subtle)] px-2 py-1 font-mono text-[11px] text-[var(--text-secondary)] transition-colors group-hover:border-[var(--border-strong)] group-hover:text-[var(--text-primary)]">
              {t('agent.open')}
            </span>
          ) : (
            <span
              aria-label={t('agent.play')}
              className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full border border-[var(--border-strong)] bg-[var(--bg-subtle)] text-[var(--text-primary)] transition-colors group-hover:border-[var(--accent)] group-hover:bg-[var(--accent)] group-hover:text-[var(--accent-fg)]"
            >
              <PlayTriangleIcon className="ml-0.5 h-3 w-3" />
            </span>
          )}
        </m.button>
      ))}
    </div>
  )
}
