import { create } from 'zustand'
import type {
  ChatMessage,
  ChatStreamEvent,
  ChatSummary,
  NavSection,
  User,
} from '../types'
import { applyChatStreamEvent } from './chat-stream'

interface ChatState {
  chats: ChatSummary[]
  currentId: string | null
  messages: ChatMessage[]
  setChats: (chats: ChatSummary[]) => void
  open: (id: string | null, messages: ChatMessage[]) => void
  addMessage: (msg: ChatMessage) => void
  applyStreamEvent: (event: ChatStreamEvent) => void
  reset: () => void
}

export const useChatStore = create<ChatState>((set, get) => ({
  chats: [],
  currentId: null,
  messages: [],
  setChats: (chats) => set({ chats }),
  open: (id, messages) => set({ currentId: id, messages }),
  addMessage: (msg) => set({ messages: [...get().messages, msg] }),
  applyStreamEvent: (event) =>
    set((state) => ({ messages: applyChatStreamEvent(state.messages, event) })),
  reset: () => set({ chats: [], currentId: null, messages: [] }),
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
