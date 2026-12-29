export function formatSize(bytes: number): string {
  if (bytes === 0) return '-'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  const i = Math.floor(Math.log(bytes) / Math.log(1024))
  return (bytes / Math.pow(1024, i)).toFixed(i > 0 ? 1 : 0) + ' ' + units[i]
}

export function formatDate(iso: string): string {
  const d = new Date(iso)
  return d.toLocaleDateString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}

// formatClock 把 344 格式化为 5:44，超过一小时为 1:05:44。
export function formatClock(sec: number): string {
  const total = Math.floor(sec)
  const h = Math.floor(total / 3600)
  const m = Math.floor((total % 3600) / 60)
  const s = String(total % 60).padStart(2, '0')
  return h > 0 ? `${h}:${String(m).padStart(2, '0')}:${s}` : `${m}:${s}`
}

const VIDEO_EXTS = ['.mp4', '.mkv', '.avi', '.webm', '.flv', '.mov']
const SUBTITLE_EXTS = ['.srt', '.ass', '.ssa', '.vtt']

export function isVideo(name: string): boolean {
  return VIDEO_EXTS.some((e) => name.toLowerCase().endsWith(e))
}

export function isSubtitle(name: string): boolean {
  return SUBTITLE_EXTS.some((e) => name.toLowerCase().endsWith(e))
}
