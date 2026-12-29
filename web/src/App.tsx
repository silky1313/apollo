import { Navigate, Outlet, Route, Routes, useLocation } from 'react-router-dom'
import { Sidebar } from './components/Sidebar'
import { MotionProvider, PageTransition } from './components/Motion'
import { VideoPage } from './pages/VideoPage'
import { VideoPlayer } from './pages/VideoPlayer'
import { AgentPage } from './pages/AgentPage'
import { LoginPage } from './pages/LoginPage'
import { CollectionSettingsPage } from './pages/CollectionSettingsPage'
import { GeneralSettingsPage } from './pages/GeneralSettingsPage'
import { MemorySettingsPage } from './pages/MemorySettingsPage'
import { PlaybackStatusPage } from './pages/PlaybackStatusPage'
import { useAuthStore } from './store'
import { fetchMe } from './api'
import { useEffect } from 'react'

function routeTransitionKey(pathname: string): string {
  if (pathname.startsWith('/agent')) return 'agent'
  if (pathname.startsWith('/videos')) return 'videos'
  return pathname
}

function Layout() {
  const { pathname } = useLocation()
  const isPlayer = pathname.startsWith('/play/')
  const isAgent = pathname.startsWith('/agent')
  const transitionKey = routeTransitionKey(pathname)

  return (
    <div className="flex h-screen w-screen overflow-hidden bg-[var(--bg-primary)]">
      <Sidebar />
      <main className="relative min-h-0 flex-1 overflow-y-auto">
        <PageTransition
          key={transitionKey}
          fadeOnly={isPlayer}
          className={isPlayer || isAgent ? 'h-full min-h-0' : 'min-h-full'}
        >
          <Outlet />
        </PageTransition>
      </main>
    </div>
  )
}

export default function App() {
  const status = useAuthStore((s) => s.status)

  useEffect(() => {
    const { signedIn, signedOut } = useAuthStore.getState()
    fetchMe()
      .then((user) => (user ? signedIn(user) : signedOut()))
      .catch(() => signedOut())
  }, [])

  if (status === 'loading') {
    return <div className="h-screen w-screen bg-[var(--bg-primary)]" />
  }
  if (status === 'guest') {
    return (
      <MotionProvider>
        <Routes>
          <Route path="/login" element={<LoginPage />} />
          <Route path="*" element={<Navigate to="/login" replace />} />
        </Routes>
      </MotionProvider>
    )
  }

  return (
    <MotionProvider>
      <Routes>
        <Route path="/login" element={<Navigate to="/videos" replace />} />
        <Route element={<Layout />}>
          <Route index element={<Navigate to="/videos" replace />} />
          <Route path="videos" element={<VideoPage />} />
          <Route path="videos/:collection/*" element={<VideoPage />} />
          <Route path="play/:collection/*" element={<VideoPlayer />} />
          <Route path="agent" element={<AgentPage />} />
          <Route path="agent/:chatId" element={<AgentPage />} />
          <Route path="settings" element={<Navigate to="/settings/general" replace />} />
          <Route path="settings/general" element={<GeneralSettingsPage />} />
          <Route path="settings/collections" element={<CollectionSettingsPage />} />
          <Route path="settings/memories" element={<MemorySettingsPage />} />
          <Route path="settings/streams" element={<PlaybackStatusPage />} />
        </Route>
        <Route path="*" element={<Navigate to="/videos" replace />} />
      </Routes>
    </MotionProvider>
  )
}
