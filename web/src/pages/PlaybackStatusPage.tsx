import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { fetchPlaybackStreams } from '../api'
import type { PlaybackStreamStatus, PlaybackTranscodeStatus, PlaybackViewerStatus } from '../types'
import { formatClock } from '../utils/format'
import { playPath } from '../utils/route'

const POLL_MS = 5000

function errorMessage(error: unknown, fallback: string): string {
  return error instanceof Error && error.message ? error.message : fallback
}

function percentOf(part: number, duration: number): number {
  if (!(duration > 0)) return 0
  return (part / duration) * 100
}

function viewerQuality(viewer: PlaybackViewerStatus): string {
  const parts = [viewer.video?.quality, viewer.audio?.quality].filter((quality): quality is string => Boolean(quality))
  return parts.join(' / ')
}

function marksFor(
  viewers: PlaybackViewerStatus[],
  kind: 'video' | 'audio',
  index: number,
  quality: string,
  duration: number,
): PlaybackViewerStatus[] {
  if (!(duration > 0)) return []
  return viewers.filter((viewer) => {
    if (viewer.progress == null) return false
    const track = viewer[kind]
    return track != null && track.index === index && track.quality === quality
  })
}

// 贴边改锚点，避免用户名画出卡片。
function labelTransform(percent: number): string {
  if (percent <= 10) return 'translateX(0)'
  if (percent >= 90) return 'translateX(-100%)'
  return 'translateX(-50%)'
}

function PlayButton({ collection, path, name }: { collection: string; path: string; name: string }) {
  const navigate = useNavigate()
  return (
    <button
      type="button"
      aria-label={`播放 ${name}`}
      onClick={() => navigate(playPath(collection, path))}
      className="shrink-0 cursor-pointer text-[var(--accent)] hover:text-[var(--accent-hover)]"
    >
      <svg viewBox="0 0 12 12" className="h-3.5 w-3.5" aria-hidden>
        <path fill="currentColor" d="M2.2 1.1v9.8L10.6 6 2.2 1.1z" />
      </svg>
    </button>
  )
}

function TranscodeLegend() {
  return (
    <div className="mt-3 flex items-center gap-4 text-xs text-[var(--text-secondary)]">
      <span className="flex items-center gap-1.5">
        <span className="h-2.5 w-2.5 rounded-sm bg-emerald-400" />
        已缓存
      </span>
      <span className="flex items-center gap-1.5">
        <span className="h-2.5 w-2.5 rounded-sm bg-amber-400" />
        正在转
      </span>
    </div>
  )
}

function TranscodeTrack({
  track,
  duration,
  viewers,
  kind,
}: {
  track: PlaybackTranscodeStatus
  duration: number
  viewers: PlaybackViewerStatus[]
  kind: 'video' | 'audio'
}) {
  const marks = marksFor(viewers, kind, track.index, track.quality, duration)
  const heads = track.heads ?? []
  return (
    <div>
      <div className="text-xs">
        #{track.index} {track.quality}
      </div>
      {marks.length > 0 && (
        <div className="relative mt-1 h-4">
          {marks.map((viewer) => {
            const at = percentOf(viewer.progress ?? 0, duration)
            return (
              <span
                key={viewer.clientId}
                className="absolute bottom-0 whitespace-nowrap text-[10px] leading-none text-[var(--text-secondary)]"
                style={{ left: `${at}%`, transform: labelTransform(at) }}
              >
                {viewer.username}
              </span>
            )
          })}
        </div>
      )}
      <div className="relative mt-1 h-2 overflow-hidden rounded-full bg-[var(--bg-tertiary)]">
        {heads.map((head, index) => (
          <div
            key={`${index}-${head.start}-${head.end}-${head.isRunning}`}
            className={`absolute inset-y-0 ${head.isRunning ? 'bg-amber-400' : 'bg-emerald-400'}`}
            style={{
              left: `${percentOf(head.start, duration)}%`,
              width: `${duration > 0 ? Math.max(percentOf(head.end - head.start, duration), 0.75) : 0}%`,
            }}
          />
        ))}
      </div>
    </div>
  )
}

function TranscodeGroup({
  label,
  tracks,
  duration,
  viewers,
  kind,
  className,
}: {
  label: string
  tracks: PlaybackTranscodeStatus[]
  duration: number
  viewers: PlaybackViewerStatus[]
  kind: 'video' | 'audio'
  className?: string
}) {
  return (
    <div className={className}>
      <div className="text-xs text-[var(--text-secondary)]">{label}</div>
      {tracks.length === 0 ? (
        <div className="mt-2 text-sm text-[var(--text-secondary)]">无</div>
      ) : (
        <div className="mt-2 space-y-3">
          {tracks.map((track) => (
            <TranscodeTrack
              key={`${kind}-${track.index}-${track.quality}`}
              track={track}
              duration={duration}
              viewers={viewers}
              kind={kind}
            />
          ))}
        </div>
      )}
    </div>
  )
}

function PlaybackStreamCard({ stream }: { stream: PlaybackStreamStatus }) {
  const viewers = stream.viewers ?? []
  const videos = stream.videos ?? []
  const audios = stream.audios ?? []
  return (
    <article className="flex h-96 flex-col overflow-hidden rounded-2xl border border-black/5 bg-[var(--bg-secondary)] px-4 py-4 shadow-sm sm:px-5">
      <div className="flex items-center gap-2">
        <PlayButton collection={stream.collection} path={stream.path} name={stream.name} />
        <h2 className="min-w-0 flex-1 break-all text-base font-semibold leading-snug">{stream.name}</h2>
      </div>
      <div className="mt-2 text-xs leading-5 text-[var(--text-secondary)]">
        <div>collection：{stream.collection}</div>
        <div className="break-all">path：{stream.path}</div>
      </div>

      <div className="mt-3 min-h-0 flex-1 overflow-y-auto overscroll-contain">
        <div className="border-t border-black/10 pt-3">
          <div className="text-xs text-[var(--text-secondary)]">观众</div>
          {viewers.length === 0 ? (
            <div className="mt-2 text-sm text-[var(--text-secondary)]">没有正在观看的人</div>
          ) : (
            <ul className="mt-2 space-y-3">
              {viewers.map((viewer) => {
                const quality = viewerQuality(viewer)
                return (
                  <li key={viewer.clientId} className="flex items-center justify-between gap-3">
                    <div className="min-w-0">
                      <div className="truncate text-sm font-medium">{viewer.username}</div>
                      {quality && <div className="text-xs text-[var(--text-secondary)]">{quality}</div>}
                    </div>
                    {viewer.progress != null && (
                      <div className="shrink-0 text-xs tabular-nums text-[var(--text-secondary)]">
                        {formatClock(viewer.progress)} / {formatClock(stream.duration)}
                      </div>
                    )}
                  </li>
                )
              })}
            </ul>
          )}
        </div>

        <div className="mt-3 border-t border-black/10 pt-3">
          <TranscodeGroup label="视频转码" tracks={videos} duration={stream.duration} viewers={viewers} kind="video" />
          <TranscodeGroup
            label="音频转码"
            tracks={audios}
            duration={stream.duration}
            viewers={viewers}
            kind="audio"
            className="mt-4"
          />
          <TranscodeLegend />
        </div>
      </div>
    </article>
  )
}

export function PlaybackStatusPage() {
  const [streams, setStreams] = useState<PlaybackStreamStatus[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [reloadKey, setReloadKey] = useState(0)

  useEffect(() => {
    let cancelled = false

    const load = async (silent: boolean) => {
      if (!silent) {
        setLoading(true)
        setError('')
      }
      try {
        const data = await fetchPlaybackStreams()
        if (cancelled) return
        setStreams(data)
        setError('')
      } catch (err) {
        if (cancelled) return
        setError(errorMessage(err, '加载播放状态失败'))
      } finally {
        if (!cancelled) setLoading(false)
      }
    }

    void load(false)
    const timer = window.setInterval(() => void load(true), POLL_MS)
    return () => {
      cancelled = true
      window.clearInterval(timer)
    }
  }, [reloadKey])

  const retry = () => {
    setLoading(true)
    setError('')
    setReloadKey((key) => key + 1)
  }

  return (
    <div className="mx-auto w-full max-w-5xl p-4 sm:p-6">
      <h1 className="text-2xl font-bold">播放状态</h1>
      <p className="mt-1 text-sm text-[var(--text-secondary)]">当前正在播放的文件和转码进度。</p>

      {loading && (
        <div className="flex items-center gap-2 py-12 text-[var(--text-secondary)]">
          <div className="h-4 w-4 animate-spin rounded-full border-2 border-[var(--accent)] border-t-transparent" />
          加载中...
        </div>
      )}

      {!loading && error && (
        <div className="mt-4 flex flex-wrap items-center justify-between gap-3 rounded-lg border border-red-500/20 bg-red-500/10 px-4 py-3 text-sm text-red-400">
          <span>{error}</span>
          <button type="button" onClick={retry} className="shrink-0 font-medium hover:underline">
            重试
          </button>
        </div>
      )}

      {!loading && !error && streams.length === 0 && (
        <div className="mt-4 rounded-2xl border border-black/5 bg-[var(--bg-secondary)] py-16 text-center text-[var(--text-secondary)]">
          <div className="text-sm">当前没有正在播放的文件</div>
        </div>
      )}

      {!loading && !error && streams.length > 0 && (
        <div className="mt-4 grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
          {streams.map((stream) => (
            <PlaybackStreamCard key={`${stream.collection}/${stream.path}`} stream={stream} />
          ))}
        </div>
      )}
    </div>
  )
}
