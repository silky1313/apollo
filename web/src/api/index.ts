import type {
  VideoCollection,
  VideoCollectionDetails,
  VideoCollectionInput,
  FileItem,
  VideoSearchHit,
  ChatEvent,
  ChatMessage,
  ChatSummary,
  ChatTurnResult,
  User,
  UserMemory,
  PlaybackStreamStatus,
  VideoViewHistory,
  ProgressReport,
  MediaInfo,
} from '../types'
import { acceptLanguage, t } from '../i18n'
import { useAuthStore } from '../store'

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message)
  }
}

function headers(extra?: HeadersInit): Headers {
  const h = new Headers(extra)
  if (!h.has('Accept-Language')) {
    h.set('Accept-Language', acceptLanguage())
  }
  return h
}

async function request(input: string, init?: RequestInit): Promise<Response> {
  const res = await fetch(input, { ...init, headers: headers(init?.headers) })
  if (res.status === 401) {
    useAuthStore.getState().signedOut()
  }
  return res
}

async function errorFrom(res: Response, fallback: string): Promise<ApiError> {
  const body = await res.json().catch(() => null)
  const message = body?.error || fallback
  const traceId = res.headers.get('apollo-trace-id')
  return new ApiError(res.status, traceId ? `${message} TraceId: ${traceId}` : message)
}

async function postAuth(path: string, username: string, password: string): Promise<User> {
  const res = await fetch(path, {
    method: 'POST',
    headers: headers({ 'Content-Type': 'application/json' }),
    body: JSON.stringify({ username, password }),
  })
  if (!res.ok) throw await errorFrom(res, t('api.requestFailed'))
  return res.json()
}

export function login(username: string, password: string): Promise<User> {
  return postAuth('/api/auth/login', username, password)
}

export function register(username: string, password: string): Promise<User> {
  return postAuth('/api/auth/register', username, password)
}

export async function logout(): Promise<void> {
  await fetch('/api/auth/logout', { method: 'POST', headers: headers() })
}

export async function fetchMe(): Promise<User | null> {
  const res = await fetch('/api/auth/me', { headers: headers() })
  if (res.status === 401) return null
  if (!res.ok) throw await errorFrom(res, t('api.loadUserFailed'))
  return res.json()
}

export async function fetchVideoCollections(): Promise<VideoCollection[]> {
  const res = await request('/api/videos/collections')
  if (!res.ok) throw new Error(t('api.loadLibraryFailed'))
  const data = await res.json()
  return data ?? []
}

export async function fetchVideoCollectionDetails(): Promise<VideoCollectionDetails[]> {
  const res = await request('/api/settings/videos/collections')
  if (!res.ok) throw await errorFrom(res, t('api.loadCollectionsFailed'))
  const data = await res.json()
  return data ?? []
}

export async function fetchUserMemories(): Promise<UserMemory[]> {
  const res = await request('/api/settings/memories')
  if (!res.ok) throw await errorFrom(res, t('api.loadMemoriesFailed'))
  const data = await res.json()
  return data ?? []
}

export async function fetchPlaybackStreams(): Promise<PlaybackStreamStatus[]> {
  const res = await request('/api/settings/streams')
  if (!res.ok) throw await errorFrom(res, t('api.loadStreamsFailed'))
  const data = await res.json()
  return data ?? []
}

export async function createVideoCollection(input: VideoCollectionInput): Promise<VideoCollectionDetails> {
  const res = await request('/api/settings/videos/collections', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  })
  if (!res.ok) throw await errorFrom(res, t('api.createCollectionFailed'))
  return res.json()
}

export async function updateVideoCollection(id: number, input: VideoCollectionInput): Promise<VideoCollectionDetails> {
  const res = await request(`/api/settings/videos/collections/${id}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  })
  if (!res.ok) throw await errorFrom(res, t('api.saveCollectionFailed'))
  return res.json()
}

export async function deleteVideoCollection(id: number): Promise<void> {
  const res = await request(`/api/settings/videos/collections/${id}`, { method: 'DELETE' })
  if (!res.ok) throw await errorFrom(res, t('api.deleteCollectionFailed'))
}

export async function searchVideos(query: string): Promise<VideoSearchHit[]> {
  const params = new URLSearchParams({ query })
  const res = await request(`/api/videos/search?${params}`)
  if (!res.ok) throw new Error(t('api.searchFailed'))
  const data = await res.json()
  return data ?? []
}

export async function fetchFiles(videoCollection: string, path = ''): Promise<FileItem[]> {
  const params = new URLSearchParams({ collection: videoCollection })
  if (path) params.set('path', path)
  const res = await request(`/api/videos?${params}`)
  if (!res.ok) throw new Error(t('api.loadFilesFailed'))
  const data = await res.json()
  return data ?? []
}

export async function fetchVideoViewHistory(videoCollection: string, path: string): Promise<VideoViewHistory | null> {
  const params = new URLSearchParams({ collection: videoCollection, path })
  const res = await request(`/api/videos/view_history?${params}`)
  if (res.status === 404) return null
  if (!res.ok) throw await errorFrom(res, t('api.loadProgressFailed'))
  return res.json()
}

// keepalive 让关页面、切走时发出的最后一次进度也能送达。
export async function reportProgress(report: ProgressReport, keepalive = false): Promise<void> {
  const res = await request('/api/videos/view_history', {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(report),
    keepalive,
  })
  if (!res.ok) throw await errorFrom(res, t('api.saveProgressFailed'))
}

export async function fetchPlaybackInfo(videoCollection: string, path: string): Promise<MediaInfo> {
  const params = new URLSearchParams({ collection: videoCollection, path })
  const res = await request(`/api/videos/playback/info?${params}`)
  if (!res.ok) throw await errorFrom(res, t('api.loadPlaybackFailed'))
  return res.json()
}

export async function fetchChats(): Promise<ChatSummary[]> {
  const res = await request('/api/agent/chats')
  if (!res.ok) throw await errorFrom(res, t('api.loadChatsFailed'))
  return res.json()
}

export async function createChat(): Promise<{ id: string }> {
  const res = await request('/api/agent/chats', { method: 'POST' })
  if (!res.ok) throw await errorFrom(res, t('api.createChatFailed'))
  return res.json()
}

export async function fetchChat(id: string): Promise<ChatMessage[]> {
  const res = await request(`/api/agent/chats/${id}`)
  if (!res.ok) throw await errorFrom(res, t('api.loadChatsFailed'))
  return res.json()
}

export async function deleteChat(id: string): Promise<void> {
  const res = await request(`/api/agent/chats/${id}`, { method: 'DELETE' })
  if (!res.ok) throw await errorFrom(res, t('api.deleteChatFailed'))
}

export async function sendChatMessage(
  id: string,
  content: string,
  parentId: string | null,
  onEvent: (event: ChatEvent) => void,
  signal?: AbortSignal,
): Promise<ChatTurnResult> {
  const res = await request(`/api/agent/chats/${id}/messages`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ content, parentId }),
    signal,
  })
  if (!res.ok) throw await errorFrom(res, t('api.sendFailed'))

  const reader = res.body?.getReader()
  if (!reader) throw new Error(t('api.streamUnsupported'))

  const decoder = new TextDecoder()
  let buffer = ''
  let agentEnded = false

  try {
    while (true) {
      const { done, value } = await reader.read()
      buffer += done ? decoder.decode() : decoder.decode(value, { stream: true })
      const lines = buffer.split('\n')
      buffer = done ? '' : lines.pop() || ''

      for (const line of lines) {
        if (!line.startsWith('data:')) continue
        const event: ChatEvent = JSON.parse(line.slice(5).trim())
        if (event.type === 'agent_end') agentEnded = true
        onEvent(event)
      }
      if (done) break
    }
    return agentEnded ? {} : { error: t('api.streamInterrupted') }
  } finally {
    await reader.cancel().catch(() => {})
    reader.releaseLock()
  }
}
