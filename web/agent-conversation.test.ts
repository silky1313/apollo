import assert from 'node:assert/strict'
import test from 'node:test'
import { assistantStatus, groupConversation } from './src/components/agent-conversation.ts'
import { applyChatStreamEvent } from './src/store/chat-stream.ts'
import type { ChatMessage } from './src/types/index.ts'

const createdAt = '2026-10-28T12:00:00Z'
const user = (id: string, parentId: string | null = null): ChatMessage => ({ id, parentId, role: 'user', content: '推荐电影', createdAt })
const assistant = (id: string, parentId: string | null, stopReason?: ChatMessage['stopReason']): ChatMessage => ({ id, parentId, role: 'assistant', content: id, createdAt, stopReason })
const shape = (messages: ChatMessage[], generating = false) => groupConversation(messages, generating).map((group) => ({ user: group.user?.id, assistants: group.assistants.map((message) => message.id), completed: group.completed }))

test('多assistant工具回合完成前全部展开，done前即使final stop也不提前折叠', () => {
  const messages = [user('u1'), assistant('a1', 'u1', 'toolUse'), assistant('a2', 'a1', 'toolUse'), assistant('a3', 'a2', 'stop')]
  assert.deepEqual(shape(messages, true), [{ user: 'u1', assistants: ['a1', 'a2', 'a3'], completed: false }])
  assert.deepEqual(shape(messages), [{ user: 'u1', assistants: ['a1', 'a2', 'a3'], completed: true }])
})

test('流式结束后分组与刷新历史完全一致，工具保留在各owner', () => {
  const history = [user('u1'),
    { ...assistant('a1', 'u1', 'toolUse'), tools: [{ id: 't1', name: 'search_videos', status: 'success' as const }] },
    { ...assistant('a2', 'a1', 'toolUse'), tools: [{ id: 't2', name: 'get_watch_history', status: 'error' as const }] },
    assistant('a3', 'a2', 'stop'),
  ]
  let streamed: ChatMessage[] = [{ ...history[0], id: null }]
  streamed = applyChatStreamEvent(streamed, { type: 'message_end', streamId: 'u1', message: history[0] })
  for (let i = 1; i < history.length; i++) {
    const message = history[i]
    streamed = applyChatStreamEvent(streamed, { type: 'message_start', streamId: `s${i}`, parentId: message.parentId, createdAt })
    streamed = applyChatStreamEvent(streamed, { type: 'message_end', streamId: `s${i}`, message })
  }
  assert.deepEqual(shape(streamed), shape(history))
  assert.deepEqual(groupConversation(streamed)[0].assistants.map((message) => message.tools), history.slice(1).map((message) => message.tools))
})

test('每轮按最近user祖先分组，后一轮生成不会展开之前成功回复', () => {
  const messages = [user('u1'), assistant('a1', 'u1', 'stop'), user('u2', 'a1'), assistant('a2', 'u2', 'toolUse'), assistant('a3', 'a2')]
  assert.deepEqual(shape(messages, true), [
    { user: 'u1', assistants: ['a1'], completed: true },
    { user: 'u2', assistants: ['a2', 'a3'], completed: false },
  ])
})

test('父链树的兄弟分支不会被当作同一执行过程，交错回复仍归正确user', () => {
  const messages = [user('u1'), assistant('a1', 'u1', 'toolUse'), user('u2', 'a1'), assistant('a2', 'u2', 'stop'), assistant('a3', 'a1', 'stop'), assistant('b1', 'u1', 'stop')]
  assert.deepEqual(shape(messages), [
    { user: 'u1', assistants: ['a1', 'a3'], completed: true },
    { user: 'u2', assistants: ['a2'], completed: true },
    { user: undefined, assistants: ['b1'], completed: true },
  ])
})

test('缺失parent及循环父链保守独立保留，不误归最近一轮或丢消息', () => {
  const messages = [user('u1'), assistant('orphan', 'missing', 'stop'), assistant('cycle1', 'cycle2'), assistant('cycle2', 'cycle1')]
  const groups = groupConversation(messages)
  assert.equal(groups[0].assistants.length, 0)
  assert.deepEqual(groups.flatMap((group) => group.assistants.map((message) => message.id)), ['orphan', 'cycle1', 'cycle2'])
})

test('error/aborted/length永不成功折叠，明确终态而非空文本省略号', () => {
  for (const reason of ['error', 'aborted', 'length', 'toolUse'] as const) {
    const message = { ...assistant('a1', 'u1', reason), content: '' }
    assert.equal(groupConversation([user('u1'), message])[0].completed, false)
    if (reason !== 'toolUse') assert.ok(assistantStatus(message))
  }
  assert.equal(assistantStatus({ ...assistant('a1', 'u1', 'error'), errorMessage: '模型失败' }), '模型失败')
  assert.equal(assistantStatus({ ...assistant('a1', 'u1'), content: '' }), '未完成的回复')
  assert.equal(assistantStatus({ ...assistant('a1', 'u1'), content: '' }, true), '正在生成…')
  assert.equal(assistantStatus({ ...assistant('a1', 'u1', 'stop'), content: '' }), null)
})

test('无工具的单assistant回复只有final，无执行过程消息', () => {
  const group = groupConversation([user('u1'), assistant('a1', 'u1', 'stop')])[0]
  assert.equal(group.completed, true)
  assert.equal(group.assistants.slice(0, -1).length, 0)
  assert.equal(group.assistants.at(-1)?.tools, undefined)
})
