import assert from 'node:assert/strict'
import test from 'node:test'

import type { AgentMessage, ChatMessage } from '../types'
import { searchHitsFromMessages } from './search-hits'

function chatMessage(id: string, message: AgentMessage): ChatMessage {
  return { id, parentId: null, createdAt: '2026-01-01T00:00:00.000Z', message }
}

function searchResult(text: string, isError = false): AgentMessage {
  return {
    role: 'toolResult',
    toolCallId: 'call-1',
    toolName: 'search_videos',
    content: [{ type: 'text', text }],
    isError,
    timestamp: 1,
  }
}

const blade = {
  collectionName: '电影',
  path: '银翼杀手2049/Blade.Runner.2049.mkv',
  name: 'Blade.Runner.2049.mkv',
  size: 1024,
  isDir: false,
}

const folder = {
  collectionName: '电影',
  path: '疯狂动物城/',
  name: '疯狂动物城/',
  size: 0,
  isDir: true,
}

test('collects unique search_videos hits from a conversation turn', () => {
  const hits = searchHitsFromMessages([
    chatMessage('1', {
      role: 'assistant',
      content: [{ type: 'text', text: '先搜片库' }],
      stopReason: 'toolUse',
      timestamp: 1,
    } as AgentMessage),
    chatMessage('2', searchResult(JSON.stringify([blade, folder]))),
    chatMessage('3', searchResult(JSON.stringify([blade]))),
    chatMessage('4', {
      role: 'toolResult',
      toolCallId: 'call-2',
      toolName: 'get_watch_history',
      content: [{ type: 'text', text: '{"watching":[]}' }],
      isError: false,
      timestamp: 2,
    }),
  ])

  assert.deepEqual(hits, [blade, folder])
})

test('skips failed, empty, and malformed search_videos results', () => {
  const hits = searchHitsFromMessages([
    chatMessage('1', searchResult(JSON.stringify([blade]), true)),
    chatMessage('2', searchResult('[]')),
    chatMessage('3', searchResult('not-json')),
    chatMessage('4', searchResult(JSON.stringify([{ name: 'missing-fields' }]))),
  ])

  assert.deepEqual(hits, [])
})
