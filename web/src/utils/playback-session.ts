import { reportDuration, seekTarget } from './playback'

export const PROGRESS_INTERVAL_MS = 5000

export interface PlaybackMedia {
  currentTime: number
  duration: number
  paused: boolean
  readonly seekable: { readonly length: number; end(index: number): number }
  addEventListener(type: string, listener: () => void): void
  removeEventListener(type: string, listener: () => void): void
}

export interface PlaybackReport {
  positionSec: number
  durationSec: number
  ended: boolean
  keepalive: boolean
}

interface VisibilityTarget {
  visibilityState: string
  addEventListener(type: string, listener: () => void): void
  removeEventListener(type: string, listener: () => void): void
}

export interface PlaybackWatch {
  stop(): void
  // 用户已经自己选了位置，之后不再为了续播改 currentTime。
  releaseResume(): void
}

// watchPlayback 盯着一次播放：续播点落到可播范围时补一次 seek，之后进度自己往前走。
// 用户拖动进度后不再把它拽回续播点。
export function watchPlayback(
  media: PlaybackMedia,
  options: {
    resumeSec: number
    getMediaDuration: () => number
    onReport: (report: PlaybackReport) => void
    intervalMs?: number
    document?: VisibilityTarget
  },
): PlaybackWatch {
  const intervalMs = options.intervalMs ?? PROGRESS_INTERVAL_MS
  const visibility = options.document ?? (typeof document === 'undefined' ? null : document)
  let disposed = false
  let settled = options.resumeSec <= 0
  let applying = false
  let lastReported = -1

  const report = ({ ended = false, keepalive = false } = {}) => {
    if (!settled || disposed) return
    const durationSec = reportDuration(options.getMediaDuration(), media.duration)
    const positionSec = media.currentTime
    if (durationSec === null || !Number.isFinite(positionSec)) return
    if (!ended && !keepalive && Math.abs(positionSec - lastReported) < 1) return
    lastReported = positionSec
    options.onReport({ positionSec, durationSec, ended, keepalive })
  }

  const settle = () => {
    if (settled || disposed) return
    const resumeSec = options.resumeSec
    if (Math.abs(media.currentTime - resumeSec) <= 1) {
      settled = true
      return
    }
    const seekableEnd = media.seekable.length > 0 ? media.seekable.end(media.seekable.length - 1) : 0
    const target = seekTarget(resumeSec, seekableEnd, options.getMediaDuration())
    if (target === null) return
    if (Math.abs(media.currentTime - target) <= 1) {
      settled = true
      return
    }
    applying = true
    media.currentTime = target
    applying = false
  }

  const onSeeking = () => {
    if (applying || settled) return
    // 离开片头，也不是续播点，这次是用户拖动。
    if (media.currentTime > 1 && Math.abs(media.currentTime - options.resumeSec) > 1) {
      settled = true
    }
  }

  const onPause = () => report()
  const onEnded = () => report({ ended: true })
  const onVisibility = () => {
    if (visibility?.visibilityState === 'hidden') report({ keepalive: true })
  }

  media.addEventListener('progress', settle)
  media.addEventListener('seeked', settle)
  media.addEventListener('seeking', onSeeking)
  media.addEventListener('pause', onPause)
  media.addEventListener('ended', onEnded)
  settle()

  const timer = setInterval(() => {
    if (!media.paused) report()
  }, intervalMs)
  visibility?.addEventListener('visibilitychange', onVisibility)

  return {
    releaseResume() {
      settled = true
    },
    stop() {
      clearInterval(timer)
      visibility?.removeEventListener('visibilitychange', onVisibility)
      media.removeEventListener('progress', settle)
      media.removeEventListener('seeked', settle)
      media.removeEventListener('seeking', onSeeking)
      media.removeEventListener('pause', onPause)
      media.removeEventListener('ended', onEnded)
      report({ keepalive: true })
      disposed = true
    },
  }
}
