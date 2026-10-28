import assert from 'node:assert/strict'
import test from 'node:test'
import { useChatStore } from './src/store/index.ts'
import { sendChatMessage } from './src/api/index.ts'
import { applyChatStreamEvent, failChatStream } from './src/store/chat-stream.ts'
import type { ChatMessage, ChatStreamEvent } from './src/types/index.ts'

const createdAt = '2026-10-28T12:00:00Z'
const user: ChatMessage = { id: 'u1', parentId: null, role: 'user', content: '推荐电影', createdAt }
const start = (streamId: string, parentId: string): ChatStreamEvent => ({ type: 'message_start', streamId, parentId, createdAt })
const assistant = (id: string, parentId: string, content: string, stopReason: ChatMessage['stopReason']): ChatMessage => ({ id, parentId, role: 'assistant', content, createdAt, stopReason })

test('user end只替换唯一乐观user，不误覆盖之前的user', () => {
  const earlier = { ...user, id: 'earlier' }
  const pending = { ...user, id: null, content: '新问题' }
  const messages = applyChatStreamEvent([earlier, pending], { type: 'message_end', streamId: 'u1', message: user })
  assert.deepEqual(messages.map((message) => message.id), ['earlier', 'u1'])
  assert.deepEqual(applyChatStreamEvent(messages, { type: 'message_end', streamId: 'u1', message: user }), messages)
})

test('store按streamId定位正文与工具，非最后assistant也能正确更新', () => {
  useChatStore.getState().reset()
  useChatStore.getState().open('chat', [user])
  const apply = useChatStore.getState().applyStreamEvent
  apply(start('s1', 'u1'))
  apply(start('s2', 's1'))
  apply({ type: 'content', streamId: 's1', content: '分析' })
  apply({ type: 'content', streamId: 's2', content: '正式' })
  apply({ type: 'content', streamId: 's1', content: '片库' })
  for (const tool of [
    { id: 't1', name: 'search_videos', status: 'running' as const },
    { id: 't2', name: 'get_watch_history', status: 'running' as const },
    { id: 't1', name: 'search_videos', status: 'success' as const },
  ]) apply({ type: 'tool', streamId: 's1', tool })
  apply({ type: 'tool', streamId: 's2', tool: { id: 't3', name: 'search_videos', status: 'error' } })
  const messages = useChatStore.getState().messages
  assert.equal(messages[1].content, '分析片库')
  assert.equal(messages[2].content, '正式')
  assert.deepEqual(messages[1].tools?.map((tool) => [tool.id, tool.status]), [['t1', 'success'], ['t2', 'running']])
  assert.deepEqual(messages[2].tools?.map((tool) => tool.id), ['t3'])
  useChatStore.getState().reset()
})

test('message_end以持久化正文及元数据替换节点，重复start/end不会追加', () => {
  let messages = applyChatStreamEvent([user], start('s1', 'u1'))
  messages = applyChatStreamEvent(messages, { type: 'content', streamId: 's1', content: '增量' })
  messages = applyChatStreamEvent(messages, start('s2', 'persisted-a1'))
  const final = { ...assistant('persisted-a1', 'u1', '完整正文', 'toolUse'), tools: [{ id: 't1', name: 'search_videos', status: 'success' as const }] }
  const end: ChatStreamEvent = { type: 'message_end', streamId: 's1', message: final }
  messages = applyChatStreamEvent(messages, end)
  messages = applyChatStreamEvent(messages, start('s1', 'u1'))
  messages = applyChatStreamEvent(messages, end)
  assert.equal(messages.length, 3)
  assert.deepEqual(messages[1], { ...final, streamId: 's1' })
  assert.equal(messages[2].streamId, 's2')
})

test('未知streamId不会串写其他消息；无start的end可以补持久化节点', () => {
  const messages = [user]
  assert.equal(applyChatStreamEvent(messages, { type: 'content', streamId: 'unknown', content: '串写' }), messages)
  const result = applyChatStreamEvent(messages, { type: 'message_end', streamId: 's1', message: assistant('a1', 'u1', '恢复', 'stop') })
  assert.equal(result.length, 2)
  assert.equal(result[1].id, 'a1')
})

test('网络失败或中断仅终结当前请求节点及running工具，保留已完成工具', () => {
  let messages = applyChatStreamEvent([user], start('s1', 'u1'))
  messages = applyChatStreamEvent(messages, { type: 'tool', streamId: 's1', tool: { id: 't1', name: 'search_videos', status: 'running' } })
  messages = applyChatStreamEvent(messages, { type: 'tool', streamId: 's1', tool: { id: 't2', name: 'get_watch_history', status: 'success' } })
  const old = { ...assistant('old', 'older-user', '旧回答', 'stop'), streamId: 'old-stream' }
  for (const reason of ['error', 'aborted'] as const) {
    const failed = failChatStream([old, ...messages], new Set(['u1', 's1']), reason, '中断详情')
    assert.equal(failed[0], old)
    assert.equal(failed.at(-1)?.stopReason, reason)
    assert.equal(failed.at(-1)?.errorMessage, '中断详情')
    assert.deepEqual(failed.at(-1)?.tools?.map((tool) => tool.status), ['error', 'success'])
  }
})

test('失败回调不会覆盖已收到message_end的stop/length/error/aborted/toolUse终态及工具', () => {
  for (const stopReason of ['stop', 'length', 'error', 'aborted', 'toolUse'] as const) {
    const message = {
      ...assistant('a1', 'u1', '持久化正文', stopReason),
      errorMessage: '持久化说明',
      tools: [{ id: 't1', name: 'search_videos', status: 'running' as const }],
    }
    let messages = applyChatStreamEvent([user], start('s1', 'u1'))
    messages = applyChatStreamEvent(messages, { type: 'message_end', streamId: 's1', message })
    for (const reason of ['error', 'aborted'] as const) {
      const failed = failChatStream(messages, new Set(['u1', 's1']), reason, '传输错误')
      assert.equal(failed[1], messages[1])
      assert.equal(failed[1].stopReason, stopReason)
      assert.equal(failed[1].errorMessage, '持久化说明')
      assert.equal(failed[1].tools?.[0].status, 'running')
    }
  }
})

test('失败回调只终结未收到message_end临时assistant，不修改同请求已持久化过程', () => {
  let messages = applyChatStreamEvent([user], start('s1', 'u1'))
  messages = applyChatStreamEvent(messages, { type: 'message_end', streamId: 's1', message: assistant('a1', 'u1', '执行过程', 'toolUse') })
  messages = applyChatStreamEvent(messages, start('s2', 'a1'))
  const failed = failChatStream(messages, new Set(['s1', 's2']), 'aborted', '用户中断')
  assert.equal(failed[1], messages[1])
  assert.equal(failed[1].stopReason, 'toolUse')
  assert.equal(failed[2].id, null)
  assert.equal(failed[2].stopReason, 'aborted')
  assert.equal(failed[2].errorMessage, '用户中断')
})

function streamResponse(frames: unknown[], trailingNewline = true): Response {
  const bytes = new TextEncoder().encode(frames.map((frame) => `data: ${JSON.stringify(frame)}`).join('\n\n') + (trailingNewline ? '\n\n' : ''))
  return new Response(new ReadableStream<Uint8Array>({
    start(controller) {
      for (let offset = 0; offset < bytes.length; offset += 7) controller.enqueue(bytes.slice(offset, offset + 7))
      controller.close()
    },
  }), { headers: { 'Content-Type': 'text/event-stream' } })
}

test('SSE分片及UTF8拆分解析完整边界、content与owner tool；最后done无需换行', async (t) => {
  const final = { ...assistant('a1', 'u1', '中文推荐', 'stop'), tools: [{ id: 't1', name: 'search_videos', status: 'success' as const }] }
  const frames = [
    { type: 'message_end', streamId: 'u1', message: user },
    start('s1', 'u1'),
    { content: '中文推荐', streamId: 's1' },
    { tool: { id: 't1', name: 'search_videos', status: 'success' }, streamId: 's1' },
    { type: 'message_end', streamId: 's1', message: final },
    { done: true, userMessageId: 'u1', assistantMessageId: 'a1' },
  ]
  t.mock.method(globalThis, 'fetch', async () => streamResponse(frames, false))
  const events: ChatStreamEvent[] = []
  const result = await sendChatMessage('chat', '推荐电影', null, (event) => events.push(event))
  assert.deepEqual(result, { userMessageId: 'u1', assistantMessageId: 'a1', error: undefined })
  assert.deepEqual(events.map((event) => event.type), ['message_end', 'message_start', 'content', 'tool', 'message_end'])
  assert.deepEqual(events[2], { type: 'content', streamId: 's1', content: '中文推荐' })
  assert.deepEqual(events[4], { type: 'message_end', streamId: 's1', message: final })
})

test('无owner的旧式content不会串入assistant，格式不合法边界不会创建节点', async (t) => {
  t.mock.method(globalThis, 'fetch', async () => streamResponse([
    { content: '未知归属' },
    { type: 'message_start', streamId: 's1', parentId: 9, createdAt },
    { type: 'message_end', streamId: 's1', message: { id: 'a1', role: 'assistant', content: '不完整' } },
    { done: true, userMessageId: 'u1', assistantMessageId: 'a1' },
  ]))
  const events: ChatStreamEvent[] = []
  await sendChatMessage('chat', '推荐', null, (event) => events.push(event))
  assert.deepEqual(events, [])
})

test('message_end不是done：即使assistant stop，提前断流仍拒绝', async (t) => {
  t.mock.method(globalThis, 'fetch', async () => streamResponse([
    start('s1', 'u1'),
    { type: 'message_end', streamId: 's1', message: assistant('a1', 'u1', '推荐', 'stop') },
  ]))
  const events: ChatStreamEvent[] = []
  await assert.rejects(sendChatMessage('chat', '推荐', null, (event) => events.push(event)), /响应未正常结束/)
  assert.equal(events.length, 2)
})

test('SSE失败和aborted元数据保留；错误帧携带至done结果', async (t) => {
  for (const stopReason of ['error', 'aborted'] as const) {
    const message = { ...assistant('a1', 'u1', '', stopReason), errorMessage: '执行失败' }
    t.mock.method(globalThis, 'fetch', async () => streamResponse([
      { type: 'message_end', streamId: 's1', message },
      { error: '执行失败' },
      { done: true, userMessageId: 'u1', assistantMessageId: 'a1' },
    ]))
    const events: ChatStreamEvent[] = []
    const result = await sendChatMessage('chat', '推荐', null, (event) => events.push(event))
    assert.equal(result.error, '执行失败')
    assert.deepEqual(events[0], { type: 'message_end', streamId: 's1', message })
  }
})
