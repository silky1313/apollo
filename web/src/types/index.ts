import type { AgentMessage, ChatEvent } from '@apollo/chat-protocol'

export type { AgentMessage, ChatEvent }

export type ToolExecutionEvent = Extract<
  ChatEvent,
  { type: 'tool_execution_start' | 'tool_execution_update' | 'tool_execution_end' }
>

export interface VideoCollection {
  name: string
}

export interface VideoCollectionDetails {
  id: number
  name: string
  path: string
}

export interface VideoCollectionInput {
  name: string
  path: string
}

export interface FileItem {
  name: string
  size: number
  modified: string
  path: string
  isDir?: boolean
}

export interface VideoSearchHit {
  collectionName: string
  path: string
  name: string
  size: number
  isDir: boolean
}

export interface ChatMessage {
  id: string
  parentId: string | null
  createdAt: string
  message: AgentMessage
}

export interface ChatTurnResult {
  error?: string
}

export interface ChatSummary {
  id: string
  title: string
  createdAt: string
  updatedAt: string
}

export interface User {
  id: number
  username: string
}

export interface UserMemory {
  topic: string
  content: string
}

export interface VideoViewHistory {
  collection: string
  path: string
  positionSec: number
  durationSec: number
  createdAt: string
  updatedAt: string
  resumeSec: number
}

export interface ProgressReport {
  collection: string
  path: string
  positionSec: number
  durationSec: number
  ended: boolean
}

export interface MediaSubtitle {
  index?: number | null
  title: string | null
  language: string | null
  codec: string
  extension: string | null
  isDefault: boolean
  isForced: boolean
  isHearingImpaired: boolean
  isExternal: boolean
  link: string | null
}

export interface MediaInfo {
  duration: number
  subtitles: MediaSubtitle[] | null
  fonts: string[] | null
}

export interface PlaybackHeadRange {
  start: number
  end: number
  startHead: number
  endHead: number
  isRunning: boolean
}

export interface PlaybackTranscodeStatus {
  index: number
  quality: string
  heads: PlaybackHeadRange[]
}

export interface PlaybackViewerTrack {
  index: number
  quality: string
  head: number
}

export interface PlaybackViewerStatus {
  clientId: string
  username: string
  progress: number | null
  video: PlaybackViewerTrack | null
  audio: PlaybackViewerTrack | null
}

export interface PlaybackStreamStatus {
  name: string
  collection: string
  path: string
  duration: number
  videos: PlaybackTranscodeStatus[]
  audios: PlaybackTranscodeStatus[]
  viewers: PlaybackViewerStatus[]
}
