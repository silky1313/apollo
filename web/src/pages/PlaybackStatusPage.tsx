import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { fetchPlaybackStreams } from '../api'
import { PlayTriangleIcon, StreamIcon } from '../components/Icons'
import type { PlaybackStreamStatus, PlaybackTranscodeStatus, PlaybackViewerStatus } from '../types'
import { formatClock } from '../utils/format'
import { playPath } from '../utils/route'
import { useI18n } from '../i18n'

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
  const { t } = useI18n()
  return (
    <button
      type="button"
      aria-label={t('settings.playNamed', { name })}
      onClick={() => navigate(playPath(collection, path))}
      className="mt-0.5 flex h-7 w-7 shrink-0 cursor-pointer items-center justify-center rounded-lg border border-[var(--border-hairline)] bg-[var(--bg-subtle)] text-[var(--accent-blue)] transition-colors hover:border-[var(--border-strong)] hover:bg-[var(--bg-hover)] hover:text-[var(--accent-blue-hover)]"
    >
      <PlayTriangleIcon className="h-3 w-3" />
    </button>
  )
}

function TranscodeLegend() {
  const { t } = useI18n()
  return (
    <div className="flex items-center gap-3 rounded-md border border-[var(--border-hairline)] bg-[var(--bg-subtle)] px-3 py-1.5 text-[12px] text-[var(--text-secondary)]">
      <span className="inline-flex items-center gap-1.5">
        <span className="h-2 w-2 rounded-full bg-[var(--status-cached)]" />
        {t('settings.cached')}
      </span>
      <span className="text-[var(--border-strong)]" aria-hidden>
        ·
      </span>
      <span className="inline-flex items-center gap-1.5">
        <span className="h-2 w-2 rounded-full bg-[var(--status-running)]" />
        {t('settings.running')}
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
      <div className="font-mono text-[12px] text-[var(--text-secondary)]">
        #{track.index} {track.quality}
      </div>
      {marks.length > 0 && (
        <div className="relative mt-1.5 h-4">
          {marks.map((viewer) => {
            const at = percentOf(viewer.progress ?? 0, duration)
            return (
              <span
                key={viewer.clientId}
                className="absolute bottom-0 whitespace-nowrap font-mono text-[10px] leading-none text-[var(--text-secondary)]"
                style={{ left: `${at}%`, transform: labelTransform(at) }}
              >
                {viewer.username}
              </span>
            )
          })}
        </div>
      )}
      <div className="relative mt-1.5 h-2 overflow-hidden rounded-full bg-[var(--bg-active)]">
        {heads.map((head, index) => (
          <div
            key={`${index}-${head.start}-${head.end}-${head.isRunning}`}
            className={`absolute inset-y-0 ${head.isRunning ? 'bg-[var(--status-running)]' : 'bg-[var(--status-cached)]'}`}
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
  const { t } = useI18n()
  return (
    <div className={className}>
      <div className="text-[11px] font-medium tracking-[0.04em] text-[var(--text-tertiary)]">{label}</div>
      {tracks.length === 0 ? (
        <div className="mt-2 text-[13px] text-[var(--text-tertiary)]">{t('settings.none')}</div>
      ) : (
        <div className="mt-2.5 space-y-3.5">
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
  const { t } = useI18n()
  const viewers = stream.viewers ?? []
  const videos = stream.videos ?? []
  const audios = stream.audios ?? []
  return (
    <article className="rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-surface)] p-6">
      <div className="flex items-start gap-3">
        <PlayButton collection={stream.collection} path={stream.path} name={stream.name} />
        <div className="min-w-0 flex-1">
          <h2 className="break-all text-[15px] font-semibold leading-snug text-[var(--text-primary)]">{stream.name}</h2>
          <div className="mt-1 break-all font-mono text-[12px] text-[var(--text-tertiary)]">
            <span>{stream.collection}</span>
            <span className="mx-1.5 text-[var(--border-strong)]" aria-hidden>
              /
            </span>
            <span>{stream.path}</span>
          </div>
        </div>
      </div>

      <div className="my-5 border-t border-[var(--border-hairline)]" />

      <div className="grid gap-6 md:grid-cols-[220px_minmax(0,1fr)]">
        <div className="min-w-0">
          <div className="text-[11px] font-medium tracking-[0.04em] text-[var(--text-tertiary)]">{t('settings.viewers')}</div>
          {viewers.length === 0 ? (
            <div className="mt-2.5 text-[13px] text-[var(--text-tertiary)]">{t('settings.noViewers')}</div>
          ) : (
            <ul className="mt-2.5 space-y-3">
              {viewers.map((viewer) => {
                const quality = viewerQuality(viewer)
                return (
                  <li key={viewer.clientId} className="space-y-0.5">
                    <div className="flex items-baseline justify-between gap-2">
                      <span className="truncate text-[13px] font-medium text-[var(--text-primary)]">
                        {viewer.username}
                      </span>
                      {viewer.progress != null && (
                        <span className="shrink-0 font-mono text-[11px] tabular-nums text-[var(--text-secondary)]">
                          {formatClock(viewer.progress)} / {formatClock(stream.duration)}
                        </span>
                      )}
                    </div>
                    {quality && <div className="font-mono text-[11px] text-[var(--text-tertiary)]">{quality}</div>}
                  </li>
                )
              })}
            </ul>
          )}
        </div>

        <div className="min-w-0 md:border-l md:border-[var(--border-hairline)] md:pl-6">
          <TranscodeGroup label={t('settings.videoTranscode')} tracks={videos} duration={stream.duration} viewers={viewers} kind="video" />
          <TranscodeGroup
            label={t('settings.audioTranscode')}
            tracks={audios}
            duration={stream.duration}
            viewers={viewers}
            kind="audio"
            className="mt-5"
          />
        </div>
      </div>
    </article>
  )
}

export function PlaybackStatusPage() {
  const { t } = useI18n()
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
        setError(errorMessage(err, t('api.loadStreamsFailed')))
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
    <div className="mx-auto w-full max-w-[920px] px-6 py-8 sm:px-12 sm:py-10">
      <div className="mb-8 flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="text-[26px] font-semibold tracking-[-0.02em] text-[var(--text-primary)]">{t('settings.streamsTitle')}</h1>
          <p className="mt-1 text-[13px] text-[var(--text-secondary)]">{t('settings.streamsHint')}</p>
        </div>
        <TranscodeLegend />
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
          <button type="button" onClick={retry} className="shrink-0 font-medium hover:underline">
            {t('common.retry')}
          </button>
        </div>
      )}

      {!loading && !error && streams.length === 0 && (
        <div className="flex flex-col items-center justify-center rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-subtle)] py-16 text-center">
          <StreamIcon className="mb-3 h-7 w-7 text-[var(--text-tertiary)]" />
          <div className="text-[14px] font-medium text-[var(--text-secondary)]">{t('settings.streamsEmpty')}</div>
        </div>
      )}

      {!loading && !error && streams.length > 0 && (
        <div className="space-y-4">
          {streams.map((stream) => (
            <PlaybackStreamCard key={`${stream.collection}/${stream.path}`} stream={stream} />
          ))}
        </div>
      )}
    </div>
  )
}
