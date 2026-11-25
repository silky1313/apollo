import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { selectAudioTrack, selectQuality, selectTextTrack } from '@videojs/core/dom'
import { VideoPlayer as VjsPlayer, VideoSkin, usePlayer } from '@videojs/react/video'
import { HlsJsVideo } from '@videojs/react/media/hlsjs-video'
import { fetchPlaybackInfo, fetchVideoViewHistory, reportProgress } from '../api'
import { PgsSubtitle } from '../components/PgsSubtitle'
import { formatClock } from '../utils/format'
import {
  applySubtitleOffset,
  isBitmapSubtitle,
  isPlayableSubtitle,
  playbackMasterUrl,
  subtitleLabel,
  subtitleVttUrl,
  type PlayableSubtitle,
} from '../utils/playback'
import { watchPlayback } from '../utils/playback-session'
import { videosPath } from '../utils/route'

// 页面走局域网 HTTP 时不是安全上下文，crypto.randomUUID 不可用。
function newClientId(): string {
  const bytes = new Uint8Array(16)
  crypto.getRandomValues(bytes)
  bytes[6] = (bytes[6] & 0x0f) | 0x40
  bytes[8] = (bytes[8] & 0x3f) | 0x80
  const hex = Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('')
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`
}

const RESUME_NOTICE_MS = 6000
// 局域网片库先按最高兼容档起播，避免窗口尺寸把片源压成需要转码的低分辨率。
const INITIAL_BANDWIDTH = 50_000_000

type Picker = 'subtitle' | 'audio' | 'quality' | null

interface PlaybackSession {
  key: string
  resumeSec: number | null
  duration: number
  subtitles: PlayableSubtitle[]
  shown: PlayableSubtitle | null
  subtitlesReady: boolean
  offset: number
  picker: Picker
}

function emptySession(key: string): PlaybackSession {
  return {
    key,
    resumeSec: null,
    duration: 0,
    subtitles: [],
    shown: null,
    subtitlesReady: false,
    offset: 0,
    picker: null,
  }
}

export function VideoPlayer() {
  const params = useParams()
  const collection = params.collection ?? ''
  const path = params['*'] ?? ''
  const navigate = useNavigate()
  const clientId = useMemo(() => newClientId(), [collection, path])
  const mediaKey = `${collection}\0${path}`
  const [session, setSession] = useState(() => emptySession(mediaKey))
  if (session.key !== mediaKey) setSession(emptySession(mediaKey))
  const active = session.key === mediaKey ? session : emptySession(mediaKey)

  const [resumedAt, setResumedAt] = useState<number | null>(null)

  const handleBack = () => {
    if (window.history.length > 1) {
      navigate(-1)
      return
    }
    const dir = path.split('/').slice(0, -1).join('/')
    navigate(videosPath(collection, dir))
  }

  const patch = useCallback(
    (next: Partial<PlaybackSession>) => {
      setSession((current) => (current.key === mediaKey ? { ...current, ...next } : current))
    },
    [mediaKey],
  )

  useEffect(() => {
    let disposed = false
    fetchVideoViewHistory(collection, path)
      .then((rec) => {
        if (disposed) return
        patch({ resumeSec: rec && rec.resumeSec > 0 ? rec.resumeSec : 0 })
      })
      .catch(() => {
        if (!disposed) patch({ resumeSec: 0 })
      })
    return () => {
      disposed = true
    }
  }, [collection, path, patch])

  useEffect(() => {
    let disposed = false
    fetchPlaybackInfo(collection, path)
      .then((info) => {
        if (disposed) return
        const playable = (info.subtitles ?? []).filter(isPlayableSubtitle)
        patch({
          duration: info.duration,
          subtitles: playable,
          shown: playable.find((item) => item.isDefault) ?? null,
          subtitlesReady: true,
        })
      })
      .catch(() => {
        if (!disposed) patch({ subtitlesReady: true })
      })
    return () => {
      disposed = true
    }
  }, [collection, path, patch])

  useEffect(() => {
    setResumedAt(active.resumeSec !== null && active.resumeSec > 0 ? active.resumeSec : null)
  }, [active.resumeSec, mediaKey])

  useEffect(() => {
    if (resumedAt === null) return
    const timer = setTimeout(() => setResumedAt(null), RESUME_NOTICE_MS)
    return () => clearTimeout(timer)
  }, [resumedAt])

  return (
    <VjsPlayer>
      <PlayerScreen
        collection={collection}
        path={path}
        clientId={clientId}
        resumeSec={active.resumeSec}
        duration={active.duration}
        subtitles={active.subtitles}
        shown={active.shown}
        subtitlesReady={active.subtitlesReady}
        offset={active.offset}
        picker={active.picker}
        resumedAt={resumedAt}
        onBack={handleBack}
        onOffset={(offset) => patch({ offset })}
        onShown={(shown) => patch({ shown, offset: 0, picker: null })}
        onPicker={(picker) => patch({ picker })}
        onRestart={() => setResumedAt(null)}
      />
    </VjsPlayer>
  )
}

function PlayerScreen({
  collection,
  path,
  clientId,
  resumeSec,
  duration,
  subtitles,
  shown,
  subtitlesReady,
  offset,
  picker,
  resumedAt,
  onBack,
  onOffset,
  onShown,
  onPicker,
  onRestart,
}: {
  collection: string
  path: string
  clientId: string
  resumeSec: number | null
  duration: number
  subtitles: PlayableSubtitle[]
  shown: PlayableSubtitle | null
  subtitlesReady: boolean
  offset: number
  picker: Picker
  resumedAt: number | null
  onBack: () => void
  onOffset: (offset: number) => void
  onShown: (subtitle: PlayableSubtitle | null) => void
  onPicker: (picker: Picker) => void
  onRestart: () => void
}) {
  const audio = usePlayer(selectAudioTrack)
  const quality = usePlayer(selectQuality)
  const text = usePlayer(selectTextTrack)
  const videoRef = useRef<HTMLVideoElement | null>(null)
  const [videoEl, setVideoEl] = useState<HTMLVideoElement | null>(null)
  const setVideo = useCallback((node: HTMLVideoElement | null) => {
    videoRef.current = node
    setVideoEl(node)
  }, [])
  const releaseResumeRef = useRef<() => void>(() => {})
  const mediaDurationRef = useRef(duration)
  mediaDurationRef.current = duration
  const offsetRef = useRef(offset)
  offsetRef.current = offset
  const [showControls, setShowControls] = useState(true)
  const controlsTimer = useRef<ReturnType<typeof setTimeout> | null>(null)

  const masterUrl = playbackMasterUrl(collection, path, clientId)
  const source = useMemo(() => {
    if (resumeSec === null) return null
    // hls.js 只在 startPosition 还是默认值时才读播放列表的 EXT-X-START。
    const src = resumeSec > 0 ? `${masterUrl}#t=${resumeSec}` : masterUrl
    return {
      src,
      type: 'application/vnd.apple.mpegurl' as const,
      preferPlayback: 'mse' as const,
      capRenditionToPlayerSize: false,
      engine: {
        hlsJs: {
          abrEwmaDefaultEstimate: INITIAL_BANDWIDTH,
          // 音轨大约 4 秒一段，续播点常落在音视频分片的缝上。默认只跨 0.5 秒，跨不过就停在当前帧。
          maxBufferHole: 5,
          maxSeekHole: 5,
          ...(resumeSec > 0 ? { startPosition: resumeSec } : {}),
        },
      },
    }
  }, [masterUrl, resumeSec])

  const wantedTextId = shown ? textTrackId(subtitles, shown) : null
  useEffect(() => {
    if (!subtitlesReady || !text) return
    text.selectSubtitlesTrack(wantedTextId)
  }, [text, wantedTextId, subtitlesReady])

  useEffect(() => {
    const video = videoRef.current
    if (!video || duration <= 0) return
    pinMediaDuration(video, duration)
  }, [videoEl, duration])

  useEffect(() => {
    const video = videoRef.current
    if (!video || resumeSec === null) return
    const watch = watchPlayback(video, {
      resumeSec,
      getMediaDuration: () => mediaDurationRef.current,
      onReport: ({ keepalive, ...report }) => {
        reportProgress({ collection, path, ...report }, keepalive).catch(() => {})
      },
    })
    releaseResumeRef.current = watch.releaseResume
    return () => {
      releaseResumeRef.current = () => {}
      watch.stop()
    }
  }, [videoEl, collection, path, resumeSec])

  useEffect(() => {
    const video = videoRef.current
    if (!video) return
    const tracks = video.textTracks
    const bound = new Set<TextTrack>()
    const onCue = () => applySubtitleOffset(video, offsetRef.current)
    const bind = () => {
      for (let i = 0; i < tracks.length; i++) {
        const track = tracks[i]
        if (!track || bound.has(track)) continue
        if (track.kind !== 'subtitles' && track.kind !== 'captions') continue
        bound.add(track)
        track.addEventListener('addcue', onCue)
      }
    }
    bind()
    tracks.addEventListener('addtrack', bind)
    onCue()
    return () => {
      tracks.removeEventListener('addtrack', bind)
      for (const track of bound) track.removeEventListener('addcue', onCue)
    }
  }, [videoEl])

  useEffect(() => {
    const video = videoRef.current
    if (!video) return
    applySubtitleOffset(video, offset)
  }, [offset, videoEl])

  const handleMouseMove = useCallback(() => {
    setShowControls(true)
    if (controlsTimer.current) clearTimeout(controlsTimer.current)
    controlsTimer.current = setTimeout(() => setShowControls(false), 3000)
  }, [])

  const restartFromBeginning = () => {
    releaseResumeRef.current()
    if (videoRef.current) videoRef.current.currentTime = 0
    onRestart()
  }

  const audios = audio?.audioTrackList ?? []
  const renditions = quality?.videoRenditionList ?? []
  const autoQuality = !renditions.some((item) => item.selected)
  const bitmap = shown !== null && isBitmapSubtitle(shown)

  return (
    <div className="absolute inset-0 bg-black" onMouseMove={handleMouseMove}>
      <VideoSkin className="player-stage" style={{ width: '100%', height: '100%' }}>
        {source && (
          <HlsJsVideo
            ref={setVideo}
            autoPlay
            playsInline
            preload="auto"
            source={source}
          >
            {subtitles.map((subtitle, index) => {
              if (isBitmapSubtitle(subtitle)) return null
              const id = `subtitle-${index}`
              return (
                <track
                  key={`${masterUrl}:${id}`}
                  id={id}
                  kind="subtitles"
                  src={subtitleVttUrl(subtitle.link)}
                  srcLang={subtitle.language || 'zh'}
                  label={subtitleLabel(subtitle)}
                  default={shown === subtitle}
                />
              )
            })}
          </HlsJsVideo>
        )}
        {bitmap && shown && videoEl && (
          <PgsSubtitle key={shown.link} video={videoEl} url={shown.link} offsetSec={offset} />
        )}
        <div
          className={`absolute bottom-20 right-4 z-30 flex items-center gap-2 transition-opacity duration-300 ${
            showControls ? 'opacity-100' : 'pointer-events-none opacity-0'
          }`}
        >
          <button
            onClick={() => onOffset(offset - 0.5)}
            className="rounded bg-black/60 px-2 py-1 text-xs text-white/80 backdrop-blur-sm hover:bg-black/80"
          >
            字幕 -0.5s
          </button>
          <span className="rounded bg-black/60 px-2 py-1 text-xs text-white/60 backdrop-blur-sm">
            {offset > 0 ? '+' : ''}
            {offset.toFixed(1)}s
          </span>
          <button
            onClick={() => onOffset(offset + 0.5)}
            className="rounded bg-black/60 px-2 py-1 text-xs text-white/80 backdrop-blur-sm hover:bg-black/80"
          >
            字幕 +0.5s
          </button>
          {renditions.length > 1 && (
            <button
              onClick={() => onPicker('quality')}
              className="rounded bg-black/60 px-2 py-1 text-xs text-white/80 backdrop-blur-sm hover:bg-black/80"
            >
              清晰度
            </button>
          )}
          {audios.length > 1 && (
            <button
              onClick={() => onPicker('audio')}
              className="rounded bg-black/60 px-2 py-1 text-xs text-white/80 backdrop-blur-sm hover:bg-black/80"
            >
              音轨
            </button>
          )}
          <button
            onClick={() => onPicker('subtitle')}
            className="rounded bg-[var(--accent)] px-2 py-1 text-xs text-white hover:bg-[var(--accent-hover)]"
          >
            字幕
          </button>
        </div>
        {picker === 'subtitle' && (
          <TrackPicker title="选择字幕" onClose={() => onPicker(null)}>
            {!subtitlesReady ? (
              <p className="py-4 text-center text-sm text-[var(--text-secondary)]">正在加载字幕</p>
            ) : subtitles.length === 0 ? (
              <p className="py-4 text-center text-sm text-[var(--text-secondary)]">未找到字幕</p>
            ) : (
              <>
                <PickerButton active={shown === null} onClick={() => onShown(null)}>
                  关闭
                </PickerButton>
                {subtitles.map((subtitle) => (
                  <PickerButton
                    key={subtitle.link}
                    active={shown === subtitle}
                    onClick={() => onShown(subtitle)}
                  >
                    {subtitleLabel(subtitle)}
                  </PickerButton>
                ))}
              </>
            )}
          </TrackPicker>
        )}
        {picker === 'audio' && (
          <TrackPicker title="选择音轨" onClose={() => onPicker(null)}>
            {audios.map((track, index) => (
              <PickerButton
                key={track.id}
                active={track.enabled}
                onClick={() => {
                  audio?.selectAudioTrack(track.id)
                  onPicker(null)
                }}
              >
                {track.label || track.language || `音轨 ${index + 1}`}
              </PickerButton>
            ))}
          </TrackPicker>
        )}
        {picker === 'quality' && (
          <TrackPicker title="选择清晰度" onClose={() => onPicker(null)}>
            <PickerButton
              active={autoQuality}
              onClick={() => {
                quality?.selectVideoRendition('auto')
                onPicker(null)
              }}
            >
              自动
            </PickerButton>
            {renditions.map((rendition, index) => (
              <PickerButton
                key={rendition.id}
                active={rendition.selected}
                onClick={() => {
                  quality?.selectVideoRendition(rendition.id)
                  onPicker(null)
                }}
              >
                {renditionLabel(rendition, index)}
              </PickerButton>
            ))}
          </TrackPicker>
        )}
      </VideoSkin>

      <div
        className={`absolute left-0 right-0 top-0 z-10 flex items-center gap-4 bg-gradient-to-b from-black/80 to-transparent px-4 py-3 transition-opacity duration-300 ${
          showControls ? 'opacity-100' : 'opacity-0'
        }`}
      >
        <button
          onClick={onBack}
          className="flex items-center gap-2 rounded-lg px-3 py-1.5 text-sm text-white/80 transition-colors hover:bg-white/10 hover:text-white"
        >
          ← 返回
        </button>
        <span className="truncate text-sm text-white/60">{path.split('/').pop()}</span>
      </div>

      {resumedAt !== null && (
        <div className="absolute bottom-20 left-4 z-10 flex items-center gap-3 rounded-lg bg-black/70 px-3 py-2 text-xs text-white/90 backdrop-blur-sm">
          <span>已从 {formatClock(resumedAt)} 继续播放</span>
          <button onClick={restartFromBeginning} className="text-[var(--accent)] hover:underline">
            从头播放
          </button>
        </div>
      )}
    </div>
  )
}

function textTrackId(subtitles: readonly PlayableSubtitle[], subtitle: PlayableSubtitle): string | null {
  const index = subtitles.indexOf(subtitle)
  if (index < 0 || isBitmapSubtitle(subtitle)) return null
  return `subtitle-${index}`
}

function renditionLabel(rendition: { height?: number; bitrate?: number }, index: number): string {
  if (rendition.height) return `${rendition.height}p`
  if (rendition.bitrate) return `${Math.round(rendition.bitrate / 1000)} kbps`
  return `清晰度 ${index + 1}`
}

function TrackPicker({
  title,
  onClose,
  children,
}: {
  title: string
  onClose: () => void
  children: ReactNode
}) {
  return (
    <div className="absolute inset-0 z-40 flex items-center justify-center bg-black/60 backdrop-blur-sm">
      <div className="w-96 rounded-xl border border-black/10 bg-[var(--bg-secondary)] p-4 shadow-2xl">
        <div className="mb-3 flex items-center justify-between">
          <h3 className="font-medium">{title}</h3>
          <button onClick={onClose} className="text-[var(--text-secondary)] hover:text-[var(--text-primary)]">
            ✕
          </button>
        </div>
        <div className="max-h-64 space-y-1 overflow-y-auto">{children}</div>
      </div>
    </div>
  )
}

function PickerButton({
  active = false,
  onClick,
  children,
}: {
  active?: boolean
  onClick: () => void
  children: ReactNode
}) {
  return (
    <button
      onClick={onClick}
      className={`w-full rounded-lg px-3 py-2 text-left text-sm transition-colors hover:bg-[var(--bg-hover)] ${
        active ? 'bg-[var(--accent)] font-medium text-white hover:bg-[var(--accent-hover)]' : ''
      }`}
    >
      {children}
    </button>
  )
}

// 关键帧扫完前播放列表没有全片时长，皮肤进度条读的是元素 duration。
function pinMediaDuration(video: HTMLVideoElement, duration: number) {
  if (!Number.isFinite(duration) || duration <= 0) return
  if (video.dataset.pinnedDuration === String(duration)) return
  const native = Object.getOwnPropertyDescriptor(HTMLMediaElement.prototype, 'duration')
  if (!native?.get) return
  Object.defineProperty(video, 'duration', {
    configurable: true,
    get() {
      const reported = native.get?.call(this) as number
      if (!Number.isFinite(reported) || reported + 1 < duration) return duration
      return reported
    },
  })
  video.dataset.pinnedDuration = String(duration)
  video.dispatchEvent(new Event('durationchange'))
}
