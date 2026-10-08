import type { Config } from "./config.js"
import { buildMoviePrompt } from "./prompt.js"
import { parseSSELine } from "./sse.js"
import type { Message } from "./types.js"

// streamMovieChat 调用模型并写出 SSE。模型接入之后换成 pi 时只改这里。
export async function streamMovieChat(
  cfg: Config,
  messages: Message[],
  contextInfo: string,
  write: (chunk: string) => void,
  signal: AbortSignal,
): Promise<void> {
  const upstream = await fetch(`${cfg.baseURL}/chat/completions`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      ...(cfg.apiKey ? { Authorization: `Bearer ${cfg.apiKey}` } : {}),
    },
    body: JSON.stringify({
      model: cfg.model,
      stream: true,
      messages: [{ role: "system", content: buildMoviePrompt(contextInfo) }, ...messages],
    }),
    signal,
  })

  if (!upstream.ok || !upstream.body) {
    const text = upstream.body ? await upstream.text() : "empty response"
    write(sseError(`API error (status ${upstream.status}): ${text.slice(0, 500)}`))
    write("data: [DONE]\n\n")
    return
  }

  const reader = upstream.body.getReader()
  const decoder = new TextDecoder()
  let buffer = ""
  try {
    while (true) {
      const { done, value } = await reader.read()
      if (done) break
      buffer += decoder.decode(value, { stream: true })
      const lines = buffer.split("\n")
      buffer = lines.pop() ?? ""
      for (const line of lines) {
        const event = parseSSELine(line)
        if (event.kind === "done") {
          write("data: [DONE]\n\n")
          return
        }
        if (event.kind === "data") write(`data: ${event.data}\n\n`)
      }
    }
  } catch (err) {
    if (signal.aborted) return
    const message = err instanceof Error ? err.message : String(err)
    write(sseError(message))
  }
  write("data: [DONE]\n\n")
}

function sseError(message: string): string {
  return `data: ${JSON.stringify({ error: message })}\n\n`
}
