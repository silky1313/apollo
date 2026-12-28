import { useNavigate } from 'react-router-dom'
import type { VideoSearchHit } from '../types'
import { formatSize } from '../utils/format'
import { playPath, videosPath } from '../utils/route'

export function SearchHitCards({ hits }: { hits: VideoSearchHit[] }) {
  const navigate = useNavigate()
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
      {hits.map((hit) => (
        <button
          key={`${hit.collectionName}/${hit.path}`}
          type="button"
          onClick={() => openHit(hit)}
          className="flex w-full items-center gap-3 rounded-xl border border-black/5 bg-[var(--bg-secondary)] px-4 py-3 text-left hover:bg-[var(--bg-hover)]"
        >
          <span aria-hidden>{hit.isDir ? '📁' : '▶'}</span>
          <span className="min-w-0 flex-1">
            <span className="block truncate text-sm">{hit.name}</span>
            <span className="block truncate text-xs text-[var(--text-secondary)]">
              {hit.collectionName} · {hit.path}
            </span>
          </span>
          <span className="shrink-0 text-xs text-[var(--text-secondary)]">{hit.isDir ? '打开' : formatSize(hit.size)}</span>
          {!hit.isDir && <span className="shrink-0 text-xs text-[var(--accent)]">播放</span>}
        </button>
      ))}
    </div>
  )
}
