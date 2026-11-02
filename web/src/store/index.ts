import { create } from 'zustand'
import type { ChatEvent, ChatMessage, ChatSummary, NavSection, User } from '../types'
import { applyChatEvent, chatStreamState, clearChatStream, type ChatStreamState } from './chat-stream'

interface ChatState extends ChatStreamState {
  chats: ChatSummary[]
  currentId: string | null
  setChats: (chats: ChatSummary[]) => void
  open: (id: string | null, messages: ChatMessage[]) => void
  applyStreamEvent: (event: ChatEvent) => void
  clearStream: () => void
  reset: () => void
}

export const useChatStore = create<ChatState>((set) => ({
  chats: [],
  currentId: null,
  ...chatStreamState(),
  setChats: (chats) => set({ chats }),
  open: (id, messages) => set({ currentId: id, ...chatStreamState(messages) }),
  applyStreamEvent: (event) => set((state) => applyChatEvent(state, event)),
  clearStream: () => set((state) => clearChatStream(state)),
  reset: () => set({ chats: [], currentId: null, ...chatStreamState() }),
}))

interface NavState {
  section: NavSection
  setSection: (s: NavSection) => void
}

export const useNavStore = create<NavState>((set) => ({
  section: 'video',
  setSection: (section) => set({ section }),
}))

type AuthStatus = 'loading' | 'guest' | 'authed'

interface AuthState {
  status: AuthStatus
  user: User | null
  signedIn: (user: User) => void
  signedOut: () => void
}

export const useAuthStore = create<AuthState>((set) => ({
  status: 'loading',
  user: null,
  signedIn: (user) => set({ status: 'authed', user }),
  signedOut: () => {
    useChatStore.getState().reset()
    useNavStore.getState().setSection('video')
    set({ status: 'guest', user: null })
  },
}))
