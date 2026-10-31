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
  const [video, setVideo] = useState<{
    collection: string
    path: string
  } | null>(null)

  // useEffect 是页面打开后执行的，通常是发送请求啥的
  // 这里是check用户是否还存在
  useEffect(() => {
    const { signedIn, signedOut } = useAuthStore.getState()
    fetchMe()
      .then((user) => (user ? signedIn(user) : signedOut()))
      .catch(() => signedOut())
  }, [])

  // 这里check是否需要跳转页面
  useEffect(() => {
    if (status !== 'authed') setVideo(null)
    // window.location.search 获取的url？后的参数，有chat则跳转至agent页面
    else if (new URLSearchParams(window.location.search).has('chat')) useNavStore.getState().setSection('agent')
  }, [status])

  if (status === 'loading') {
    return <div className="h-screen w-screen bg-[var(--bg-primary)]" />
  }
  if (status === 'guest') {
    return <LoginPage />
  }

  const renderContent = () => {
    if (video) {
      return <VideoPlayer collection={video.collection} path={video.path} onBack={() => setVideo(null)} />
    }
    switch (section) {
      case 'agent':
        return <AgentPage />
      default:
        return <VideoPage onPlayVideo={(collection, path) => setVideo({ collection, path })} />
    }
  }

  return (
    <div className="flex h-screen w-screen overflow-hidden bg-[var(--bg-primary)]">
      <Sidebar onNavigate={() => setVideo(null)} />
      <main className="flex-1 overflow-y-auto">{renderContent()}</main>
    </div>
  )
}
