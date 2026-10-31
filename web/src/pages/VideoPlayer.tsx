import { useEffect, useRef, useState, useCallback } from 'react'
import videojs from 'video.js'
import type Player from 'video.js/dist/types/player'
import 'video.js/dist/video-js.css'
import {
  getStreamUrl,
  getSubtitleUrl,
  fetchFiles,
  fetchVideoViewHistory,
  reportProgress,
} from '../api'
import { formatClock, isSubtitle } from '../utils/format'
import type { FileItem } from '../types'

const PROGRESS_INTERVAL_MS = 5000
const RESUME_NOTICE_MS = 6000

interface VideoPlayerProps {
  collection: string
  path: string
  onBack: () => void
}

export function VideoPlayer({ collection, path, onBack }: VideoPlayerProps) {
  const videoRef = useRef<HTMLDivElement>(null)
  const playerRef = useRef<Player | null>(null)
  const [subtitleOffset, setSubtitleOffset] = useState(0)
  const [showSubPicker, setShowSubPicker] = useState(false)
  const [subtitleFiles, setSubtitleFiles] = useState<FileItem[]>([])
  const [showControls, setShowControls] = useState(true)
  const [resumedAt, setResumedAt] = useState<number | null>(null)
  const controlsTimer = useRef<ReturnType<typeof setTimeout> | null>(null)

  useEffect(() => {
    if (!videoRef.current) return

    const videoEl = document.createElement('video-js')
    videoEl.classList.add('vjs-big-play-centered')
    videoRef.current.appendChild(videoEl)

    const player = videojs(videoEl, {
      autoplay: true,
      controls: true,
      fluid: false,
      fill: true,
      preload: 'auto',
      sources: [{ src: getStreamUrl(collection, path), type: 'video/mp4' }],
    })

    playerRef.current = player

    // Try loading default subtitle
    const subUrl = getSubtitleUrl(collection, path)
    fetch(subUrl, { method: 'HEAD' })
      .then((res) => {
        if (res.ok) {
          player.addRemoteTextTrack(
            {
              kind: 'subtitles',
              src: subUrl,
              srclang: 'zh',
              label: '默认字幕',
              default: true,
            },
            false,
          )
        }
      })
      .catch(() => {})

    let disposed = false
    // 续播位置生效之前不上报，避免片头的 0 秒覆盖掉上次的位置。
    let reportEnabled = false
    let pendingSeek: number | null = null
    let lastReported = -1

    const report = ({ ended = false, keepalive = false } = {}) => {
      if (!reportEnabled || player.isDisposed()) return
      const durationSec = player.duration() ?? NaN
      const positionSec = player.currentTime() ?? NaN
      if (
        !Number.isFinite(durationSec) ||
        durationSec <= 0 ||
        !Number.isFinite(positionSec)
      )
        return
      if (!ended && Math.abs(positionSec - lastReported) < 1) return
      lastReported = positionSec
      reportProgress(
        { collection, path, positionSec, durationSec, ended },
        keepalive,
      ).catch(() => {})
    }

    const applySeek = () => {
      if (pendingSeek === null || player.readyState() < 1) return
      player.currentTime(pendingSeek)
      pendingSeek = null
      reportEnabled = true
    }

    player.on('loadedmetadata', applySeek)
    player.on('pause', () => report())
    player.on('ended', () => report({ ended: true }))

    fetchVideoViewHistory(collection, path)
      .then((rec) => {
        if (disposed) return
        if (rec && rec.resumeSec > 0) {
          pendingSeek = rec.resumeSec
          setResumedAt(rec.resumeSec)
          applySeek()
        } else {
          reportEnabled = true
        }
      })
      .catch(() => {
        if (!disposed) reportEnabled = true
      })

    const timer = window.setInterval(() => {
      if (!player.paused()) report()
    }, PROGRESS_INTERVAL_MS)

    const onVisibility = () => {
      if (document.visibilityState === 'hidden') report({ keepalive: true })
    }
    document.addEventListener('visibilitychange', onVisibility)

    return () => {
      disposed = true
      window.clearInterval(timer)
      document.removeEventListener('visibilitychange', onVisibility)
      report({ keepalive: true })
      setResumedAt(null)
      if (playerRef.current) {
        playerRef.current.dispose()
        playerRef.current = null
      }
    }
  }, [collection, path])

  useEffect(() => {
    if (resumedAt === null) return
    const t = setTimeout(() => setResumedAt(null), RESUME_NOTICE_MS)
    return () => clearTimeout(t)
  }, [resumedAt])

  const restartFromBeginning = () => {
    playerRef.current?.currentTime(0)
    setResumedAt(null)
  }

  const handleMouseMove = useCallback(() => {
    setShowControls(true)
    if (controlsTimer.current) clearTimeout(controlsTimer.current)
    controlsTimer.current = setTimeout(() => setShowControls(false), 3000)
  }, [])

  const adjustOffset = (delta: number) => {
    const newOffset = subtitleOffset + delta
    setSubtitleOffset(newOffset)

    if (playerRef.current) {
      const tracks =
        playerRef.current.remoteTextTracks() as unknown as TextTrack[]
      for (const track of tracks) {
        if (track.kind === 'subtitles' && track.cues) {
          for (let j = 0; j < track.cues.length; j++) {
            const cue = track.cues[j] as VTTCue
            cue.startTime += delta
            cue.endTime += delta
          }
        }
      }
    }
  }

  const loadSubtitlePicker = async () => {
    try {
      const dir = path.split('/').slice(0, -1).join('/')
      const files = await fetchFiles(collection, dir)
      setSubtitleFiles(files.filter((f) => !f.isDir && isSubtitle(f.name)))
    } catch {
      setSubtitleFiles([])
    }
    setShowSubPicker(true)
  }

  const loadSubtitle = (subPath: string) => {
    if (playerRef.current) {
      // Remove existing tracks
      const tracks = playerRef.current.remoteTextTracks()
      while (tracks.length > 0) {
        const first = (tracks as unknown as TextTrack[])[0]
        playerRef.current.removeRemoteTextTrack(
          first as unknown as HTMLTrackElement,
        )
      }

      playerRef.current.addRemoteTextTrack(
        {
          kind: 'subtitles',
          src: getSubtitleUrl(collection, subPath),
          srclang: 'zh',
          label: subPath.split('/').pop() || '字幕',
          default: true,
        },
        false,
      )
      setSubtitleOffset(0)
    }
    setShowSubPicker(false)
  }

  return (
    <div
      className="relative h-full w-full bg-black"
      onMouseMove={handleMouseMove}
    >
      <div ref={videoRef} className="h-full w-full" />

      {/* Top bar */}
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
        <span className="truncate text-sm text-white/60">
          {path.split('/').pop()}
        </span>
      </div>

      {resumedAt !== null && (
        <div className="absolute bottom-20 left-4 z-10 flex items-center gap-3 rounded-lg bg-black/70 px-3 py-2 text-xs text-white/90 backdrop-blur-sm">
          <span>已从 {formatClock(resumedAt)} 继续播放</span>
          <button
            onClick={restartFromBeginning}
            className="text-[var(--accent)] hover:underline"
          >
            从头播放
          </button>
        </div>
      )}

      {/* Subtitle controls */}
      <div
        className={`absolute bottom-20 right-4 z-10 flex items-center gap-2 transition-opacity duration-300 ${
          showControls ? 'opacity-100' : 'opacity-0'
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
        <button
          onClick={loadSubtitlePicker}
          className="rounded bg-[var(--accent)] px-2 py-1 text-xs text-white hover:bg-[var(--accent-hover)]"
        >
          添加字幕
        </button>
      </div>

      {/* Subtitle picker modal */}
      {showSubPicker && (
        <div className="absolute inset-0 z-20 flex items-center justify-center bg-black/60 backdrop-blur-sm">
          <div className="w-96 rounded-xl border border-black/10 bg-[var(--bg-secondary)] p-4 shadow-2xl">
            <div className="mb-3 flex items-center justify-between">
              <h3 className="font-medium">选择字幕文件</h3>
              <button
                onClick={() => setShowSubPicker(false)}
                className="text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
              >
                ✕
              </button>
            </div>
            {subtitleFiles.length === 0 ? (
              <p className="py-4 text-center text-sm text-[var(--text-secondary)]">
                未找到字幕文件
              </p>
            ) : (
              <div className="max-h-64 space-y-1 overflow-y-auto">
                {subtitleFiles.map((f) => (
                  <button
                    key={f.path}
                    onClick={() => loadSubtitle(f.path)}
                    className="w-full rounded-lg px-3 py-2 text-left text-sm transition-colors hover:bg-[var(--bg-hover)]"
                  >
                    📝 {f.name}
                  </button>
                ))}
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  )
}
