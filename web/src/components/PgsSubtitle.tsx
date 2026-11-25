import { useEffect, useRef } from 'react'
import { PgsRenderer } from 'libpgs'
import pgsWorkerUrl from 'libpgs/dist/libpgs.worker.js?url'

interface PgsSubtitleProps {
  video: HTMLVideoElement
  url: string
  offsetSec: number
}

// PGS 是位图字幕，浏览器的 <track> 画不了。libpgs 把 .sup 解成图片，按视频时间贴到画布上。
// 字幕整份解析完才出现，这期间不暂停视频。
// 正的 offsetSec 表示字幕延后，和文本字幕把 cue 时间往后推是同一个方向。
export function PgsSubtitle({ video, url, offsetSec }: PgsSubtitleProps) {
  const hostRef = useRef<HTMLDivElement>(null)
  const rendererRef = useRef<PgsRenderer | null>(null)

  useEffect(() => {
    const host = hostRef.current
    if (!host) return

    const canvas = document.createElement('canvas')
    canvas.className = 'pointer-events-none absolute inset-0 h-full w-full'
    host.appendChild(canvas)

    const renderer = new PgsRenderer({
      workerUrl: pgsWorkerUrl,
      video,
      canvas,
      subUrl: url,
      aspectRatio: 'contain',
      timeOffset: -offsetSec,
    })
    rendererRef.current = renderer
    void renderer.ready.catch(() => {})

    return () => {
      renderer.dispose()
      rendererRef.current = null
      canvas.remove()
    }
    // 偏移只改 timeOffset。把 offsetSec 放进依赖会重新下载整份 .sup。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [video, url])

  useEffect(() => {
    const renderer = rendererRef.current
    if (!renderer) return
    renderer.timeOffset = -offsetSec
  }, [offsetSec])

  return <div ref={hostRef} className="pgs-subtitle pointer-events-none absolute inset-0 z-[2]" />
}
