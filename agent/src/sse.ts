export type SSEEvent = { kind: "skip" } | { kind: "done" } | { kind: "data"; data: string }

// parseSSELine 把上游 OpenAI 兼容流里的一行转成前端使用的 content 事件。
export function parseSSELine(line: string): SSEEvent {
  const trimmed = line.trim()
  if (!trimmed.startsWith("data: ")) return { kind: "skip" }

  const data = trimmed.slice(6)
  if (data === "[DONE]") return { kind: "done" }

  try {
    const chunk = JSON.parse(data) as {
      choices?: { delta?: { content?: string } }[]
    }
    const content = chunk.choices?.[0]?.delta?.content ?? ""
    if (!content) return { kind: "skip" }
    return { kind: "data", data: JSON.stringify({ content }) }
  } catch {
    return { kind: "data", data }
  }
}
