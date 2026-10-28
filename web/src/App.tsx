import { Sidebar } from './components/Sidebar'
import { VideoPage } from './pages/VideoPage'
import { VideoPlayer } from './pages/VideoPlayer'
import { AgentPage } from './pages/AgentPage'
import { LoginPage } from './pages/LoginPage'
import { useAuthStore, useNavStore } from './store'
import { fetchMe } from './api'
import { useEffect, useState } from 'react'

export default function App() {
  const section = useNavStore((s) => s.section)
  const status = useAuthStore((s) => s.status)
  const [videoPath, setVideoPath] = useState<string | null>(null)

  useEffect(() => {
    const { signedIn, signedOut } = useAuthStore.getState()
    fetchMe()
      .then((user) => (user ? signedIn(user) : signedOut()))
      .catch(() => signedOut())
  }, [])

  useEffect(() => {
    if (status !== 'authed') setVideoPath(null)
    else if (new URLSearchParams(window.location.search).has('chat')) useNavStore.getState().setSection('agent')
  }, [status])

  if (status === 'loading') {
    return <div className="h-screen w-screen bg-[var(--bg-primary)]" />
  }
  if (status === 'guest') {
    return <LoginPage />
  }

  const renderContent = () => {
    if (videoPath) {
      return <VideoPlayer path={videoPath} onBack={() => setVideoPath(null)} />
    }
    switch (section) {
      case 'agent':
        return <AgentPage />
      default:
        return <VideoPage onPlayVideo={setVideoPath} />
    }
  }

  return (
    <div className="flex h-screen w-screen overflow-hidden bg-[var(--bg-primary)]">
      <Sidebar onNavigate={() => setVideoPath(null)} />
      <main className="flex-1 overflow-y-auto">
        {renderContent()}
      </main>
    </div>
  )
}
