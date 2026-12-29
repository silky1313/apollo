import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { AnimatePresence, m } from 'motion/react'
import { selectTextTrack } from '@videojs/core/dom'
import { VideoPlayer as VjsPlayer, VideoSkin, usePlayer } from '@videojs/react/video'
import { HlsJsVideo } from '@videojs/react/media/hlsjs-video'
import { fetchPlaybackInfo, fetchVideoViewHistory, reportProgress } from '../api'
import { ArrowLeftIcon, CheckIcon, CloseIcon, SubtitleFileIcon } from '../components/Icons'
import { FAST_TRANSITION, MODAL_TRANSITION, TAP_BUTTON } from '../components/Motion'
import { AssSubtitle } from '../components/AssSubtitle'
import { PgsSubtitle } from '../components/PgsSubtitle'
import { formatClock } from '../utils/format'
import { t, useI18n } from '../i18n'
import {
  applySubtitleOffset,
  isAssSubtitle,
  isBitmapSubtitle,
  isCanvasSubtitle,
  isPlayableSubtitle,
  playbackMasterUrl,
  subtitleLabel,
  subtitleVttUrl,
  toggleSubtitle,
  type PlayableSubtitle,
} from '../utils/playback'
import { watchPlayback } from '../utils/playback-session'
import { videosPath } from '../utils/route'

const playbackClientStorageKey = 'apollo.playback.clientId'

// 页面走局域网 HTTP 时不是安全上下文，crypto.randomUUID 不可用。
function newClientId(): string {
  const bytes = new Uint8Array(16)
  crypto.getRandomValues(bytes)
  bytes[6] = (bytes[6] & 0x0f) | 0x40
  bytes[8] = (bytes[8] & 0x3f) | 0x80
  const hex = Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('')
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`
}

// 同一个标签页共用一个 clientId，切集时后端才能认出是同一个人换片。
function tabClientId(): string {
  const existing = sessionStorage.getItem(playbackClientStorageKey)
  if (existing) return existing
  const id = newClientId()
  sessionStorage.setItem(playbackClientStorageKey, id)
  return id
}

const RESUME_NOTICE_MS = 6000
const SUBTITLE_NOTICE_MS = 1500
const CONTROLS_IDLE_MS = 3000
// 局域网片库先按最高兼容档起播，避免窗口尺寸把片源压成需要转码的低分辨率。
const INITIAL_BANDWIDTH = 50_000_000

type Picker = 'subtitle' | null

interface PlaybackSession {
  key: string
  resumeSec: number | null
  duration: number
  subtitles: PlayableSubtitle[]
  shown: PlayableSubtitle | null
  remembered: PlayableSubtitle | null
  subtitlesReady: boolean
  fonts: string[]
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
    remembered: null,
    subtitlesReady: false,
    fonts: [],
    offset: 0,
    picker: null,
  }
}

export function VideoPlayer() {
  const params = useParams()
  const collection = params.collection ?? ''
  const path = params['*'] ?? ''
  const navigate = useNavigate()
  const [clientId] = useState(tabClientId)
  const mediaKey = `${collection}\0${path}`
  const [session, setSession] = useState(() => emptySession(mediaKey))
  if (session.key !== mediaKey) setSession(emptySession(mediaKey))
  const active = session.key === mediaKey ? session : emptySession(mediaKey)

  const [resumedAt, setResumedAt] = useState<number | null>(null)
  const [subtitleNotice, setSubtitleNotice] = useState<{ id: number; text: string } | null>(null)
  const sessionRef = useRef(active)
  sessionRef.current = active
  const noticeSeq = useRef(0)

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
        const initial = playable.find((item) => item.isDefault) ?? null
        patch({
          duration: info.duration,
          subtitles: playable,
          shown: initial,
          remembered: initial,
          fonts: info.fonts ?? [],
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

  useEffect(() => {
    setSubtitleNotice(null)
  }, [mediaKey])

  useEffect(() => {
    if (!subtitleNotice) return
    const timer = setTimeout(() => setSubtitleNotice(null), SUBTITLE_NOTICE_MS)
    return () => clearTimeout(timer)
  }, [subtitleNotice])

  const selectSubtitle = useCallback(
    (shown: PlayableSubtitle | null) => {
      setSession((current) => {
        if (current.key !== mediaKey) return current
        return {
          ...current,
          shown,
          remembered: shown ?? current.shown ?? current.remembered,
          offset: 0,
          picker: null,
        }
      })
    },
    [mediaKey],
  )

  // V 只开关同一条字幕，不重置时间偏移。
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key.toLowerCase() !== 'v' || event.metaKey || event.ctrlKey || event.altKey || event.repeat || event.isComposing) {
        return
      }
      const target = event.target
      if (target instanceof HTMLElement) {
        const tag = target.tagName
        if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || target.isContentEditable) return
      }
      const current = sessionRef.current
      if (current.key !== mediaKey || !current.subtitlesReady) return
      const next = toggleSubtitle(current.subtitles, current.shown, current.remembered)
      const unchanged = next.shown === current.shown && next.remembered === current.remembered
      event.preventDefault()
      if (unchanged) {
        if (current.subtitles.length === 0) {
          setSubtitleNotice({ id: ++noticeSeq.current, text: t('player.subtitleMissing') })
        }
        return
      }
      setSession((latest) => {
        if (latest.key !== mediaKey) return latest
        const applied = toggleSubtitle(latest.subtitles, latest.shown, latest.remembered)
        if (applied.shown === latest.shown && applied.remembered === latest.remembered) return latest
        return { ...latest, ...applied, picker: null }
      })
      setSubtitleNotice({
        id: ++noticeSeq.current,
        text: next.shown ? subtitleLabel(next.shown) : t('player.subtitleClosed'),
      })
    }
    window.addEventListener('keydown', onKey, true)
    return () => window.removeEventListener('keydown', onKey, true)
  }, [mediaKey])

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
        fonts={active.fonts}
        offset={active.offset}
        picker={active.picker}
        resumedAt={resumedAt}
        subtitleNotice={subtitleNotice?.text ?? null}
        onBack={handleBack}
        onOffset={(offset) => patch({ offset })}
        onShown={selectSubtitle}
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
  fonts,
  offset,
  picker,
  resumedAt,
  subtitleNotice,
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
  fonts: string[]
  offset: number
  picker: Picker
  resumedAt: number | null
  subtitleNotice: string | null
  onBack: () => void
  onOffset: (offset: number) => void
  onShown: (subtitle: PlayableSubtitle | null) => void
  onPicker: (picker: Picker) => void
  onRestart: () => void
}) {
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
  const [paused, setPaused] = useState(true)
  const [chromeIdle, setChromeIdle] = useState(false)
  const controlsTimer = useRef<ReturnType<typeof setTimeout> | null>(null)
  const pickerRef = useRef(picker)
  pickerRef.current = picker
  const { t } = useI18n()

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

  const bumpControls = useCallback(() => {
    setShowControls(true)
    setChromeIdle(false)
    if (controlsTimer.current) clearTimeout(controlsTimer.current)
    controlsTimer.current = setTimeout(() => {
      if (pickerRef.current) return
      setShowControls(false)
      setChromeIdle(true)
    }, CONTROLS_IDLE_MS)
  }, [])

  useEffect(() => {
    const video = videoRef.current
    if (!video) return
    const syncPaused = () => setPaused(video.paused)
    const onPause = () => {
      setPaused(true)
      bumpControls()
    }
    const onPlay = () => {
      setPaused(false)
      bumpControls()
    }
    video.addEventListener('pause', onPause)
    video.addEventListener('play', onPlay)
    syncPaused()
    bumpControls()
    return () => {
      video.removeEventListener('pause', onPause)
      video.removeEventListener('play', onPlay)
      if (controlsTimer.current) clearTimeout(controlsTimer.current)
    }
  }, [videoEl, bumpControls])

  useEffect(() => {
    if (!picker) return
    setShowControls(true)
    setChromeIdle(false)
    if (controlsTimer.current) clearTimeout(controlsTimer.current)
  }, [picker])

  const restartFromBeginning = () => {
    releaseResumeRef.current()
    if (videoRef.current) videoRef.current.currentTime = 0
    onRestart()
  }

  const bitmap = shown !== null && isBitmapSubtitle(shown)
  const ass = shown !== null && isAssSubtitle(shown)
  const offsetText = `${offset > 0 ? '+' : ''}${offset.toFixed(1)}s`

  return (
    <div
      className={`absolute inset-0 bg-[#050507] ${paused && chromeIdle && !picker ? 'player-chrome-idle' : ''}`}
      onMouseMove={bumpControls}
    >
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
              if (isCanvasSubtitle(subtitle)) return null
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
        {ass && shown && videoEl && (
          <AssSubtitle key={shown.link} video={videoEl} url={shown.link} fonts={fonts} offsetSec={offset} />
        )}
        <div
          className={`absolute bottom-20 right-5 z-30 flex items-center gap-2 transition-opacity duration-300 ${
            showControls ? 'opacity-100' : 'pointer-events-none opacity-0'
          }`}
        >
          <div className="flex items-center overflow-hidden rounded-lg border border-white/15 bg-[#17171c]/75 backdrop-blur-md">
            <button
              type="button"
              onClick={() => onOffset(offset - 0.5)}
              aria-label={t('player.subtitleEarlier')}
              className="px-2.5 py-1.5 font-mono text-[12px] text-white/80 transition-colors hover:bg-white/10 hover:text-white"
            >
              -0.5s
            </button>
            <span className="border-x border-white/10 px-2.5 py-1.5 font-mono text-[12px] tabular-nums text-white/90">
              {offsetText}
            </span>
            <button
              type="button"
              onClick={() => onOffset(offset + 0.5)}
              aria-label={t('player.subtitleLater')}
              className="px-2.5 py-1.5 font-mono text-[12px] text-white/80 transition-colors hover:bg-white/10 hover:text-white"
            >
              +0.5s
            </button>
          </div>
          <m.button
            type="button"
            whileTap={TAP_BUTTON}
            onClick={() => onPicker(picker === 'subtitle' ? null : 'subtitle')}
            title={t('player.subtitleToggle')}
            className={`inline-flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-[12px] font-medium backdrop-blur-md transition-colors ${
              picker === 'subtitle'
                ? 'border-[var(--accent-blue)] bg-[var(--accent-blue)] text-white'
                : 'border-white/15 bg-[#17171c]/75 text-white/90 hover:bg-white/[0.15] hover:text-white'
            }`}
          >
            <SubtitleFileIcon className="h-3.5 w-3.5" />
            <span>{t('player.subtitles')}</span>
          </m.button>
        </div>
        <AnimatePresence>
          {picker === 'subtitle' && (
            <TrackPicker
              key="subtitle-picker"
              title={t('player.subtitleTitle')}
              offsetText={offsetText}
              onOffsetDec={() => onOffset(offset - 0.5)}
              onOffsetInc={() => onOffset(offset + 0.5)}
              onOffsetReset={offset !== 0 ? () => onOffset(0) : undefined}
              onClose={() => onPicker(null)}
            >
              {!subtitlesReady ? (
                <p className="py-5 text-center text-[13px] text-white/50">{t('player.subtitleLoading')}</p>
              ) : subtitles.length === 0 ? (
                <p className="py-5 text-center text-[13px] text-white/50">{t('player.subtitleMissing')}</p>
              ) : (
                <>
                  <PickerButton active={shown === null} onClick={() => onShown(null)}>
                    {t('player.subtitleOff')}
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
        </AnimatePresence>
      </VideoSkin>

      <div
        className={`absolute left-0 right-0 top-0 z-10 flex items-center gap-3.5 bg-gradient-to-b from-black/80 via-black/35 to-transparent px-5 py-4 transition-opacity duration-300 ${
          showControls ? 'opacity-100' : 'pointer-events-none opacity-0'
        }`}
      >
        <m.button
          type="button"
          whileTap={TAP_BUTTON}
          onClick={onBack}
          className="inline-flex shrink-0 items-center gap-1.5 rounded-lg border border-white/15 bg-white/[0.08] px-3 py-1.5 text-[13px] font-medium text-white/90 backdrop-blur-md transition-colors hover:bg-white/[0.15] hover:text-white"
        >
          <ArrowLeftIcon className="h-4 w-4" />
          <span>{t('player.back')}</span>
        </m.button>
        <span className="truncate text-[13px] font-medium text-white/80">{path.split('/').pop()}</span>
      </div>

      <AnimatePresence>
        {subtitleNotice && (
          <m.div
            key={subtitleNotice}
            initial={{ opacity: 0, y: -6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -4 }}
            transition={FAST_TRANSITION}
            className="pointer-events-none absolute left-1/2 top-16 z-20 -translate-x-1/2 rounded-lg border border-white/15 bg-[#17171c]/80 px-3.5 py-2 text-[12px] font-medium text-white/90 shadow-lg backdrop-blur-md"
          >
            {subtitleNotice}
          </m.div>
        )}
      </AnimatePresence>

      <AnimatePresence>
        {resumedAt !== null && (
          <m.div
            key="resume-notice"
            initial={{ opacity: 0, y: 8 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: 6 }}
            transition={FAST_TRANSITION}
            className="absolute bottom-20 left-5 z-20 flex items-center gap-3 rounded-lg border border-white/15 bg-[#17171c]/80 px-3.5 py-2 text-[12px] text-white/90 shadow-lg backdrop-blur-md"
          >
            <span>{t('player.resume', { time: formatClock(resumedAt) })}</span>
            <button
              type="button"
              onClick={restartFromBeginning}
              className="font-medium text-[#5c8ffa] transition-colors hover:text-[#7aa5ff] hover:underline"
            >
              {t('player.restart')}
            </button>
          </m.div>
        )}
      </AnimatePresence>
    </div>
  )
}

function textTrackId(subtitles: readonly PlayableSubtitle[], subtitle: PlayableSubtitle): string | null {
  const index = subtitles.indexOf(subtitle)
  if (index < 0 || isCanvasSubtitle(subtitle)) return null
  return `subtitle-${index}`
}

function TrackPicker({
  title,
  offsetText,
  onOffsetDec,
  onOffsetInc,
  onOffsetReset,
  onClose,
  children,
}: {
  title: string
  offsetText: string
  onOffsetDec: () => void
  onOffsetInc: () => void
  onOffsetReset?: () => void
  onClose: () => void
  children: ReactNode
}) {
  return (
    <m.div
      initial={{ opacity: 0 }}
      animate={{ opacity: 1 }}
      exit={{ opacity: 0 }}
      transition={{ duration: 0.14 }}
      className="absolute inset-0 z-40 flex items-end justify-end p-5 pb-32"
      onClick={onClose}
    >
      <m.div
        initial={{ opacity: 0, y: 10, scale: 0.96 }}
        animate={{ opacity: 1, y: 0, scale: 1 }}
        exit={{ opacity: 0, y: 8, scale: 0.97 }}
        transition={MODAL_TRANSITION}
        className="w-[340px] max-w-[calc(100vw-2.5rem)] rounded-xl border border-white/15 bg-[#17171c]/90 p-4 text-white shadow-2xl backdrop-blur-xl"
        onClick={(event) => event.stopPropagation()}
      >
        <div className="flex items-center justify-between gap-2">
          <h3 className="text-[14px] font-medium tracking-[-0.01em] text-white">{title}</h3>
          <div className="flex items-center gap-2">
            <span className="rounded border border-white/15 bg-white/[0.06] px-1.5 py-0.5 font-mono text-[11px] text-white/60">
              {t('player.subtitleHotkey')}
            </span>
            <button
              type="button"
              onClick={onClose}
              aria-label={t('player.subtitleClose')}
              className="flex h-6 w-6 items-center justify-center rounded-md text-white/60 transition-colors hover:bg-white/10 hover:text-white"
            >
              <CloseIcon className="h-3.5 w-3.5" />
            </button>
          </div>
        </div>

        <div className="mt-3 flex items-center gap-1 rounded-lg border border-white/10 bg-white/[0.05] p-1">
          <button
            type="button"
            onClick={onOffsetDec}
            className="flex-1 rounded-md py-1.5 font-mono text-[12px] text-white/80 transition-colors hover:bg-white/10 hover:text-white"
          >
            -0.5s
          </button>
          <button
            type="button"
            onClick={onOffsetReset}
            disabled={!onOffsetReset}
            title={onOffsetReset ? t('player.subtitleReset') : undefined}
            className="min-w-[84px] rounded-md px-2 py-1.5 text-center font-mono text-[12px] tabular-nums text-white transition-colors enabled:hover:bg-white/10 disabled:cursor-default"
          >
            {offsetText}
          </button>
          <button
            type="button"
            onClick={onOffsetInc}
            className="flex-1 rounded-md py-1.5 font-mono text-[12px] text-white/80 transition-colors hover:bg-white/10 hover:text-white"
          >
            +0.5s
          </button>
        </div>

        <div className="my-3 h-px bg-white/10" />

        <div className="max-h-60 space-y-1 overflow-y-auto">{children}</div>
      </m.div>
    </m.div>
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
      type="button"
      onClick={onClick}
      className={`flex w-full items-center justify-between gap-2 rounded-lg px-3 py-2 text-left text-[13px] transition-colors ${
        active
          ? 'bg-[#5c8ffa]/20 font-medium text-white'
          : 'text-white/75 hover:bg-white/[0.08] hover:text-white'
      }`}
    >
      <span className="truncate">{children}</span>
      {active && <CheckIcon className="h-3.5 w-3.5 shrink-0 text-[#5c8ffa]" />}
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
