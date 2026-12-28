import type { AgentMessage, ChatMessage, VideoSearchHit } from '../types'

export function searchHitsFromMessages(messages: ChatMessage[]): VideoSearchHit[] {
  const hits: VideoSearchHit[] = []
  const seen = new Set<string>()
  for (const message of messages) {
    for (const hit of searchHitsFromToolResult(message.message)) {
      const key = `${hit.collectionName}\0${hit.path}`
      if (seen.has(key)) continue
      seen.add(key)
      hits.push(hit)
    }
  }
  return hits
}

function searchHitsFromToolResult(message: AgentMessage): VideoSearchHit[] {
  if (message.role !== 'toolResult' || message.toolName !== 'search_videos' || message.isError) return []
  const text = toolResultText(message.content)
  if (!text) return []
  try {
    return parseSearchHits(JSON.parse(text))
  } catch {
    return []
  }
}

function toolResultText(content: unknown): string {
  if (typeof content === 'string') return content
  if (!Array.isArray(content)) return ''
  return content
    .map((part) => (isTextPart(part) ? part.text : ''))
    .join('')
}

function parseSearchHits(value: unknown): VideoSearchHit[] {
  if (!Array.isArray(value)) return []
  const hits: VideoSearchHit[] = []
  for (const item of value) {
    const hit = parseSearchHit(item)
    if (hit) hits.push(hit)
  }
  return hits
}

function parseSearchHit(value: unknown): VideoSearchHit | undefined {
  if (!isRecord(value)) return undefined
  if (typeof value.collectionName !== 'string' || value.collectionName === '') return undefined
  if (typeof value.path !== 'string' || value.path === '') return undefined
  if (typeof value.name !== 'string' || value.name === '') return undefined
  if (typeof value.size !== 'number' || !Number.isFinite(value.size)) return undefined
  if (typeof value.isDir !== 'boolean') return undefined
  return {
    collectionName: value.collectionName,
    path: value.path,
    name: value.name,
    size: value.size,
    isDir: value.isDir,
  }
}

function isTextPart(value: unknown): value is { type: 'text'; text: string } {
  return isRecord(value) && value.type === 'text' && typeof value.text === 'string'
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null
}
