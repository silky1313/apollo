import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { VideoPlayer as VjsPlayer, VideoSkin } from '@videojs/react/video'
import { HlsJsVideo } from '@videojs/react/media/hlsjs-video'
import { fetchPlaybackInfo, fetchVideoViewHistory, reportProgress } from '../api'
import { PgsSubtitle } from '../components/PgsSubtitle'
import { formatClock } from '../utils/format'
import {
  isBitmapSubtitle,
  isPlayableSubtitle,
  playbackMasterUrl,
  reportDuration,
  seekTarget,
  subtitleLabel,
  subtitleVttUrl,
  type PlayableSubtitle,
} from '../utils/playback'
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

const PROGRESS_INTERVAL_MS = 5000
const RESUME_NOTICE_MS = 6000
// 局域网片库先按最高兼容档起播，避免窗口尺寸把片源压成需要转码的低分辨率。
const INITIAL_BANDWIDTH = 50_000_000

interface TrackChoice {
  id: string
  label: string
  active: boolean
}

type Picker = 'subtitle' | 'audio' | 'video' | null

export function VideoPlayer() {
  const params = useParams()
  const collection = params.collection ?? ''
  const path = params['*'] ?? ''
  const navigate = useNavigate()
  const clientId = useMemo(() => newClientId(), [collection, path])

  const handleBack = () => {
    if (window.history.length > 1) {
      navigate(-1)
      return
    }
    const dir = path.split('/').slice(0, -1).join('/')
    navigate(videosPath(collection, dir))
  }

  const shellRef = useRef<HTMLDivElement>(null)
  const videoRef = useRef<HTMLVideoElement>(null)
  const pendingSeekRef = useRef<number | null>(null)
  const reportEnabledRef = useRef(false)
  const holdRef = useRef(true)
  const [holding, setHolding] = useState(true)
  const [subtitleOffset, setSubtitleOffset] = useState(0)
  const [picker, setPicker] = useState<Picker>(null)
  const [subtitles, setSubtitles] = useState<PlayableSubtitle[]>([])
  const [shownSubtitle, setShownSubtitle] = useState<PlayableSubtitle | null>(null)
  const [subtitlesReady, setSubtitlesReady] = useState(false)
  const [audioTracks, setAudioTracks] = useState<TrackChoice[]>([])
  const [videoTracks, setVideoTracks] = useState<TrackChoice[]>([])
  const [showControls, setShowControls] = useState(true)
  const [resumedAt, setResumedAt] = useState<number | null>(null)
  const controlsTimer = useRef<ReturnType<typeof setTimeout> | null>(null)

  useEffect(() => {
    const video = videoRef.current
    const shell = shellRef.current
    if (!video || !shell) return

    let disposed = false
    let applyingSeek = false
    let lastReported = -1
    const mediaDuration = { current: 0 }
    holdRef.current = true
    setHolding(true)
    pendingSeekRef.current = null
    reportEnabledRef.current = false
    setSubtitles([])
    setShownSubtitle(null)
    setSubtitlesReady(false)
    setAudioTracks([])
    setVideoTracks([])
    setPicker(null)
    setSubtitleOffset(0)

    // 分片列表在关键帧扫完前没有全片时长。用探测时长撑开进度条，再放画面。
    const reveal = () => {
      if (disposed || !holdRef.current) return
      const timeline = reportDuration(mediaDuration.current, nativeDuration(video))
      if (timeline === null || !progressVisible(shell)) return
      pinMediaDuration(video, timeline)
      holdRef.current = false
      setHolding(false)
      void video.play().catch(() => {})
    }

    const report = ({ ended = false, keepalive = false } = {}) => {
      if (!reportEnabledRef.current || disposed) return
      const durationSec = reportDuration(mediaDuration.current, video.duration)
      const positionSec = video.currentTime
      if (durationSec === null || !Number.isFinite(positionSec)) return
      if (!ended && Math.abs(positionSec - lastReported) < 1) return
      lastReported = positionSec
      reportProgress({ collection, path, positionSec, durationSec, ended }, keepalive).catch(() => {})
    }

    const applySeek = () => {
      const pending = pendingSeekRef.current
      if (pending === null || disposed) return
      const seekable = video.seekable
      const seekableEnd = seekable.length > 0 ? seekable.end(seekable.length - 1) : 0
      const target = seekTarget(pending, seekableEnd, mediaDuration.current)
      if (target === null) return
      if (Math.abs(video.currentTime - target) <= 1) {
        pendingSeekRef.current = null
        reportEnabledRef.current = true
        return
      }
      applyingSeek = true
      video.currentTime = target
      applyingSeek = false
    }

    const syncTracks = () => {
      if (disposed) return
      setAudioTracks(readTracks(video.audioTracks, 'enabled', '音轨'))
      setVideoTracks(readTracks(video.videoTracks, 'selected', '画面'))
    }

    const onLoaded = () => {
      reveal()
      applySeek()
    }
    const onSeeking = () => {
      const pending = pendingSeekRef.current
      if (applyingSeek || pending === null) return
      // 播放列表带 EXT-X-START:0，起播时会先跳到片头。这不是用户拖动。
      if (video.currentTime < 0.5 && pending > 1) return
      pendingSeekRef.current = null
      reportEnabledRef.current = true
      setResumedAt(null)
    }
    const onPause = () => report()
    const onEnded = () => report({ ended: true })

    video.addEventListener('loadedmetadata', onLoaded)
    video.addEventListener('progress', applySeek)
    video.addEventListener('durationchange', onLoaded)
    video.addEventListener('seeked', applySeek)
    video.addEventListener('seeking', onSeeking)
    video.addEventListener('pause', onPause)
    video.addEventListener('ended', onEnded)
    listenTracks(video.audioTracks, syncTracks)
    listenTracks(video.videoTracks, syncTracks)

    let frame = 0
    const watchBar = () => {
      reveal()
      if (!disposed && holdRef.current) frame = window.requestAnimationFrame(watchBar)
    }
    frame = window.requestAnimationFrame(watchBar)

    fetchVideoViewHistory(collection, path)
      .then((rec) => {
        if (disposed) return
        if (rec && rec.resumeSec > 0) {
          pendingSeekRef.current = rec.resumeSec
          setResumedAt(rec.resumeSec)
          applySeek()
        } else {
          reportEnabledRef.current = true
        }
      })
      .catch(() => {
        if (!disposed) reportEnabledRef.current = true
      })

    fetchPlaybackInfo(collection, path)
      .then((info) => {
        if (disposed) return
        mediaDuration.current = info.duration
        reveal()
        const playable = (info.subtitles ?? []).filter(isPlayableSubtitle)
        setSubtitles(playable)
        setSubtitlesReady(true)
        const preferred = playable.find((item) => item.isDefault) ?? null
        setShownSubtitle(preferred)
        applySeek()
      })
      .catch(() => {
        if (!disposed) setSubtitlesReady(true)
      })

    const timer = window.setInterval(() => {
      if (!video.paused) report()
    }, PROGRESS_INTERVAL_MS)
    const onVisibility = () => {
      if (document.visibilityState === 'hidden') report({ keepalive: true })
    }
    document.addEventListener('visibilitychange', onVisibility)

    return () => {
      disposed = true
      window.cancelAnimationFrame(frame)
      window.clearInterval(timer)
      document.removeEventListener('visibilitychange', onVisibility)
      video.removeEventListener('loadedmetadata', onLoaded)
      video.removeEventListener('progress', applySeek)
      video.removeEventListener('durationchange', onLoaded)
      video.removeEventListener('seeked', applySeek)
      video.removeEventListener('seeking', onSeeking)
      video.removeEventListener('pause', onPause)
      video.removeEventListener('ended', onEnded)
      unlistenTracks(video.audioTracks, syncTracks)
      unlistenTracks(video.videoTracks, syncTracks)
      report({ keepalive: true })
      setResumedAt(null)
    }
  }, [collection, path, clientId])

  useEffect(() => {
    if (resumedAt === null) return
    const t = setTimeout(() => setResumedAt(null), RESUME_NOTICE_MS)
    return () => clearTimeout(t)
  }, [resumedAt])

  const restartFromBeginning = () => {
    pendingSeekRef.current = null
    reportEnabledRef.current = true
    if (videoRef.current) videoRef.current.currentTime = 0
    setResumedAt(null)
  }

  const handleMouseMove = useCallback(() => {
    setShowControls(true)
    if (controlsTimer.current) clearTimeout(controlsTimer.current)
    controlsTimer.current = setTimeout(() => setShowControls(false), 3000)
  }, [])

  const adjustOffset = (delta: number) => {
    const next = subtitleOffset + delta
    setSubtitleOffset(next)
    shiftSubtitleCues(videoRef.current, delta)
  }

  const loadSubtitle = (subtitle: PlayableSubtitle) => {
    setShownSubtitle(subtitle)
    setSubtitleOffset(0)
    setPicker(null)
  }

  const selectAudio = (id: string) => {
    const video = videoRef.current
    if (!video) return
    selectListedTrack(video.audioTracks, id, 'enabled')
    setPicker(null)
  }

  const selectVideo = (id: string) => {
    const video = videoRef.current
    if (!video) return
    selectListedTrack(video.videoTracks, id, 'selected')
    setPicker(null)
  }

  return (
    <div ref={shellRef} className="absolute inset-0 bg-black" onMouseMove={handleMouseMove}>
      <VjsPlayer>
        <VideoSkin className={`player-stage${holding ? ' player-hold' : ''}`} style={{ width: '100%', height: '100%' }}>
          <HlsJsVideo
            ref={videoRef}
            playsInline
            preload="auto"
            source={{
              src: playbackMasterUrl(collection, path, clientId),
              type: 'application/vnd.apple.mpegurl',
              preferPlayback: 'mse',
              capRenditionToPlayerSize: false,
              engine: { hlsJs: { abrEwmaDefaultEstimate: INITIAL_BANDWIDTH } },
            }}
          >
            {shownSubtitle && !isBitmapSubtitle(shownSubtitle) && (
              <track
                key={shownSubtitle.link}
                kind="subtitles"
                src={subtitleVttUrl(shownSubtitle.link)}
                srcLang={shownSubtitle.language || 'zh'}
                label={subtitleLabel(shownSubtitle)}
                default
              />
            )}
          </HlsJsVideo>
          {shownSubtitle && isBitmapSubtitle(shownSubtitle) && (
            <PgsSubtitle
              key={shownSubtitle.link}
              videoRef={videoRef}
              url={shownSubtitle.link}
              offsetSec={subtitleOffset}
            />
          )}
          <div
            className={`absolute bottom-20 right-4 z-30 flex items-center gap-2 transition-opacity duration-300 ${
              showControls ? 'opacity-100' : 'pointer-events-none opacity-0'
            }`}
          >
            <button
              onClick={() => adjustOffset(-0.5)}
              className="rounded bg-black/60 px-2 py-1 text-xs text-white/80 backdrop-blur-sm hover:bg-black/80"
            >
              字幕 -0.5s
            </button>
            <span className="rounded bg-black/60 px-2 py-1 text-xs text-white/60 backdrop-blur-sm">
              {subtitleOffset > 0 ? '+' : ''}
              {subtitleOffset.toFixed(1)}s
            </span>
            <button
              onClick={() => adjustOffset(0.5)}
              className="rounded bg-black/60 px-2 py-1 text-xs text-white/80 backdrop-blur-sm hover:bg-black/80"
            >
              字幕 +0.5s
            </button>
            {videoTracks.length > 1 && (
              <button
                onClick={() => setPicker('video')}
                className="rounded bg-black/60 px-2 py-1 text-xs text-white/80 backdrop-blur-sm hover:bg-black/80"
              >
                画面
              </button>
            )}
            {audioTracks.length > 1 && (
              <button
                onClick={() => setPicker('audio')}
                className="rounded bg-black/60 px-2 py-1 text-xs text-white/80 backdrop-blur-sm hover:bg-black/80"
              >
                音轨
              </button>
            )}
            <button
              onClick={() => setPicker('subtitle')}
              className="rounded bg-[var(--accent)] px-2 py-1 text-xs text-white hover:bg-[var(--accent-hover)]"
            >
              字幕
            </button>
          </div>
          {picker === 'subtitle' && (
            <TrackPicker title="选择字幕" onClose={() => setPicker(null)}>
              {!subtitlesReady ? (
                <p className="py-4 text-center text-sm text-[var(--text-secondary)]">正在加载字幕</p>
              ) : subtitles.length === 0 ? (
                <p className="py-4 text-center text-sm text-[var(--text-secondary)]">未找到字幕</p>
              ) : (
                subtitles.map((subtitle) => (
                  <PickerButton
                    key={subtitle.link}
                    active={shownSubtitle?.link === subtitle.link}
                    onClick={() => loadSubtitle(subtitle)}
                  >
                    {subtitleLabel(subtitle)}
                  </PickerButton>
                ))
              )}
            </TrackPicker>
          )}
          {picker === 'audio' && (
            <TrackPicker title="选择音轨" onClose={() => setPicker(null)}>
              {audioTracks.map((track) => (
                <PickerButton key={track.id} active={track.active} onClick={() => selectAudio(track.id)}>
                  {track.label}
                </PickerButton>
              ))}
            </TrackPicker>
          )}
          {picker === 'video' && (
            <TrackPicker title="选择画面" onClose={() => setPicker(null)}>
              {videoTracks.map((track) => (
                <PickerButton key={track.id} active={track.active} onClick={() => selectVideo(track.id)}>
                  {track.label}
                </PickerButton>
              ))}
            </TrackPicker>
          )}
        </VideoSkin>
      </VjsPlayer>

      <div
        className={`absolute left-0 right-0 top-0 z-10 flex items-center gap-4 bg-gradient-to-b from-black/80 to-transparent px-4 py-3 transition-opacity duration-300 ${
          showControls ? 'opacity-100' : 'opacity-0'
        }`}
      >
        <button
          onClick={handleBack}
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

function progressVisible(root: HTMLElement): boolean {
  const bar = root.querySelector('.video-controls-time-slider')
  return bar instanceof HTMLElement && isShown(bar)
}

function isShown(el: HTMLElement): boolean {
  for (let node: HTMLElement | null = el; node; node = node.parentElement) {
    const style = getComputedStyle(node)
    if (style.display === 'none' || style.visibility === 'hidden') return false
  }
  return el.getClientRects().length > 0
}

function nativeDuration(video: HTMLVideoElement): number {
  const native = Object.getOwnPropertyDescriptor(HTMLMediaElement.prototype, 'duration')
  const reported = native?.get?.call(video)
  return typeof reported === 'number' ? reported : Number.NaN
}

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

function shiftSubtitleCues(video: HTMLVideoElement | null, delta: number) {
  if (!video) return
  for (const track of video.textTracks) {
    if (track.kind !== 'subtitles' || !track.cues) continue
    for (let i = 0; i < track.cues.length; i++) {
      const cue = track.cues[i]
      if (!cue) continue
      cue.startTime += delta
      cue.endTime += delta
    }
  }
}

interface ListedTrack {
  id?: string
  label?: string
  language?: string
  enabled?: boolean
  selected?: boolean
}

interface MediaTrackList {
  readonly length: number
  addEventListener(type: string, listener: () => void): void
  removeEventListener(type: string, listener: () => void): void
}

function readTracks(
  list: MediaTrackList | null | undefined,
  activeKey: 'enabled' | 'selected',
  fallback: string,
): TrackChoice[] {
  if (!list) return []
  const tracks = list as unknown as ArrayLike<ListedTrack>
  const items: TrackChoice[] = []
  for (let i = 0; i < tracks.length; i++) {
    const track = tracks[i]
    if (!track) continue
    items.push({
      id: track.id || String(i),
      label: track.label || track.language || `${fallback} ${i + 1}`,
      active: Boolean(track[activeKey]),
    })
  }
  return items
}

function selectListedTrack(
  list: MediaTrackList | null | undefined,
  id: string,
  activeKey: 'enabled' | 'selected',
) {
  if (!list) return
  const tracks = list as unknown as ArrayLike<ListedTrack>
  for (let i = 0; i < tracks.length; i++) {
    const track = tracks[i]
    if (!track) continue
    track[activeKey] = (track.id || String(i)) === id
  }
}

function listenTracks(list: MediaTrackList | null | undefined, onChange: () => void) {
  list?.addEventListener('addtrack', onChange)
  list?.addEventListener('removetrack', onChange)
  list?.addEventListener('change', onChange)
}

function unlistenTracks(list: MediaTrackList | null | undefined, onChange: () => void) {
  list?.removeEventListener('addtrack', onChange)
  list?.removeEventListener('removetrack', onChange)
  list?.removeEventListener('change', onChange)
}
