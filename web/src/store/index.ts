import { create } from 'zustand'
import type { ChatMessage, NavSection, User } from '../types'

interface ChatState {
  movieHistory: ChatMessage[]
  addMovieMessage: (msg: ChatMessage) => void
  updateLastMovieMessage: (content: string) => void
  resetMovieHistory: () => void
}

export const useChatStore = create<ChatState>((set, get) => ({
  movieHistory: [],
  addMovieMessage: (msg) => set({ movieHistory: [...get().movieHistory, msg] }),
  updateLastMovieMessage: (content) => {
    const history = [...get().movieHistory]
    if (history.length > 0 && history[history.length - 1].role === 'assistant') {
      history[history.length - 1] = { ...history[history.length - 1], content }
      set({ movieHistory: history })
    }
  },
  resetMovieHistory: () => set({ movieHistory: [] }),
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
    useChatStore.getState().resetMovieHistory()
    useNavStore.getState().setSection('video')
    set({ status: 'guest', user: null })
  },
}))
