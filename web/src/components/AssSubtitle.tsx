import { useEffect, useRef } from 'react'
import JASSUB from 'jassub'
import workerUrl from 'jassub/dist/worker/worker.js?worker&url'
import wasmUrl from 'jassub/dist/wasm/jassub-worker.wasm?url'
import wasmWorkerUrl from 'jassub/dist/wasm/jassub-worker.js?url'
import modernWasmUrl from 'jassub/dist/wasm/jassub-worker-modern.wasm?url'
import modernWasmWorkerUrl from 'jassub/dist/wasm/jassub-worker-modern.js?url'

interface AssSubtitleProps {
  video: HTMLVideoElement
  url: string
  fonts: string[]
  offsetSec: number
}

// ASS/SSA 带排版和特效，转成 VTT 会丢掉样式。JASSUB 按原文件画到画布上。
// 正的 offsetSec 表示字幕延后，和文本字幕把 cue 时间往后推是同一个方向。
export function AssSubtitle({ video, url, fonts, offsetSec }: AssSubtitleProps) {
  const hostRef = useRef<HTMLDivElement>(null)
  const rendererRef = useRef<JASSUB | null>(null)
  const fontsKey = fonts.join('\0')

  useEffect(() => {
    const host = hostRef.current
    if (!host) return

    const canvas = document.createElement('canvas')
    canvas.className = 'pointer-events-none absolute inset-0 h-full w-full'
    host.appendChild(canvas)

    const renderer = new JASSUB({
      video,
      canvas,
      subUrl: url,
      fonts,
      workerUrl,
      wasmUrl,
      wasmWorkerUrl,
      modernWasmUrl,
      modernWasmWorkerUrl,
      timeOffset: -offsetSec,
    })
    rendererRef.current = renderer
    void renderer.ready.catch((error) => {
      console.error(error)
    })

    return () => {
      rendererRef.current = null
      void renderer.destroy()
      canvas.remove()
    }
    // 偏移只改 timeOffset。把 offsetSec 放进依赖会重新下载字幕和字体。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [video, url, fontsKey])

  useEffect(() => {
    const renderer = rendererRef.current
    if (!renderer) return
    renderer.timeOffset = -offsetSec
  }, [offsetSec])

  return <div ref={hostRef} className="ass-subtitle pointer-events-none absolute inset-0 z-[2]" />
}
