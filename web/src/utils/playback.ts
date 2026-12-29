import { t } from '../i18n'
import type { MediaSubtitle } from '../types'

const TEXT_SUBTITLE_EXTENSIONS = new Set(['vtt', 'srt', 'ass', 'ssa'])
const ASS_SUBTITLE_EXTENSIONS = new Set(['ass', 'ssa'])
const BITMAP_SUBTITLE_EXTENSIONS = new Set(['sup'])

export interface PlayableSubtitle extends MediaSubtitle {
  link: string
}

export function playbackMasterUrl(collection: string, path: string, clientId: string): string {
  return `/api/videos/playback/master.m3u8?${new URLSearchParams({ collection, path, clientId })}`
}

// 关键帧分析中播放列表只公布已扫描前缀，不能把 EVENT 列表映射成无限时长直播。
export function playbackHlsJsConfig(resumeSec: number) {
  return {
    abrEwmaDefaultEstimate: 50_000_000,
    maxBufferHole: 5,
    maxSeekHole: 5,
    liveDurationInfinity: false,
    ...(resumeSec > 0 ? { startPosition: resumeSec } : {}),
  }
}

export function subtitleVttUrl(link: string): string {
  const [pathname, search = ''] = link.split('?')
  const params = new URLSearchParams(search)
  params.set('format', 'vtt')
  return `${pathname}?${params}`
}

export function isBitmapSubtitle(subtitle: MediaSubtitle): boolean {
  const extension = (subtitle.extension ?? '').toLowerCase()
  return BITMAP_SUBTITLE_EXTENSIONS.has(extension)
}

export function isAssSubtitle(subtitle: MediaSubtitle): boolean {
  const extension = (subtitle.extension ?? '').toLowerCase()
  return ASS_SUBTITLE_EXTENSIONS.has(extension)
}

export function isCanvasSubtitle(subtitle: MediaSubtitle): boolean {
  return isBitmapSubtitle(subtitle) || isAssSubtitle(subtitle)
}

export function isPlayableSubtitle(subtitle: MediaSubtitle): subtitle is PlayableSubtitle {
  const extension = (subtitle.extension ?? '').toLowerCase()
  return Boolean(subtitle.link) && (TEXT_SUBTITLE_EXTENSIONS.has(extension) || BITMAP_SUBTITLE_EXTENSIONS.has(extension))
}

// 关掉后记住当前轨；再打开时先用这条，没有再落到默认轨，最后才用第一条。
export function toggleSubtitle(
  subtitles: readonly PlayableSubtitle[],
  shown: PlayableSubtitle | null,
  remembered: PlayableSubtitle | null,
): { shown: PlayableSubtitle | null; remembered: PlayableSubtitle | null } {
  if (shown) return { shown: null, remembered: shown }
  const next =
    (remembered && subtitles.includes(remembered) ? remembered : null) ??
    subtitles.find((item) => item.isDefault) ??
    subtitles[0] ??
    null
  if (!next) return { shown: null, remembered }
  return { shown: next, remembered: next }
}

export function subtitleLabel(subtitle: MediaSubtitle): string {
  const parts = [subtitle.title, subtitle.language].filter((part): part is string => Boolean(part))
  if (subtitle.isHearingImpaired) parts.push(t('player.hearingImpaired'))
  if (subtitle.isForced) parts.push(t('player.forced'))
  if (parts.length > 0) return parts.join(' · ')
  const name = subtitle.link?.split('?')[0]?.split('/').pop()
  return name ? decodeURIComponent(name) : t('player.subtitles')
}

// seekTarget 在分片列表还没覆盖续播点时返回 null，调用方继续等。
// 续播点已经超过已知全片时长时，夹到当前可播末尾。
export function seekTarget(pendingSec: number, seekableEnd: number, mediaDuration: number): number | null {
  if (!Number.isFinite(seekableEnd) || seekableEnd <= 0) return null
  if (pendingSec <= seekableEnd) return pendingSec
  if (Number.isFinite(mediaDuration) && mediaDuration > 0 && pendingSec >= mediaDuration) {
    return seekableEnd
  }
  return null
}

// reportDuration 优先用媒体信息里的全片时长。
// 播放列表还在增长时，播放器给出的时长只是已经公布的分片。
export function reportDuration(mediaDuration: number, playerDuration: number): number | null {
  if (Number.isFinite(mediaDuration) && mediaDuration > 0) return mediaDuration
  if (Number.isFinite(playerDuration) && playerDuration > 0) return playerDuration
  return null
}

export interface CueTiming {
  startTime: number
  endTime: number
}

const cueOriginals = new WeakMap<CueTiming, { start: number; end: number }>()

// 偏移记在 cue 第一次出现时的时间上。之后改偏移按这个原点重写，轨道重载不会把增量再加一遍。
export function writeCueOffset(cue: CueTiming, offsetSec: number): void {
  let original = cueOriginals.get(cue)
  if (!original) {
    original = { start: cue.startTime, end: cue.endTime }
    cueOriginals.set(cue, original)
  }
  const startTime = original.start + offsetSec
  const endTime = original.end + offsetSec
  if (cue.startTime !== startTime) cue.startTime = startTime
  if (cue.endTime !== endTime) cue.endTime = endTime
}

export function applySubtitleOffset(video: HTMLVideoElement, offsetSec: number): void {
  for (const track of video.textTracks) {
    if (track.kind !== 'subtitles' && track.kind !== 'captions') continue
    const cues = track.cues
    if (!cues) continue
    for (let i = 0; i < cues.length; i++) {
      const cue = cues[i]
      if (cue) writeCueOffset(cue, offsetSec)
    }
  }
}
