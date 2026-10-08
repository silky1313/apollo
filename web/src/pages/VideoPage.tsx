import { useState, useCallback } from 'react'
import { fetchFiles } from '../api'
import { FileList } from '../components/FileList'
import { CollectionGrid } from '../components/CollectionGrid'
import { Breadcrumb } from '../components/Breadcrumb'
import type { FileItem } from '../types'
import { isVideo } from '../utils/format'

interface VideoPageProps {
  onPlayVideo: (path: string) => void
}

export function VideoPage({ onPlayVideo }: VideoPageProps) {
  const [path, setPath] = useState('')
  const [files, setFiles] = useState<FileItem[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [initialized, setInitialized] = useState(false)

  const load = useCallback(async (p: string) => {
    setLoading(true)
    setError('')
    try {
      const data = await fetchFiles(p || undefined)
      setFiles(data)
      setPath(p)
    } catch {
      setError('加载失败，请检查后端服务是否启动')
    } finally {
      setLoading(false)
    }
  }, [])

  if (!initialized) {
    setInitialized(true)
    load('')
  }

  const handleClick = (file: FileItem) => {
    if (file.isDir) {
      load(file.path)
    } else if (isVideo(file.name)) {
      onPlayVideo(file.path)
    }
  }

  return (
    <div className="p-6">
      <h1 className="mb-4 text-2xl font-bold">电影</h1>
      <Breadcrumb path={path} onNavigate={load} />
      {loading && <Loading />}
      {error && <ErrorMsg msg={error} />}
      {!loading && !error && (
        files.length > 0 && files[0].isCollection
          ? <CollectionGrid items={files} onClick={handleClick} />
          : <FileList files={files} onClick={handleClick} />
      )}
    </div>
  )
}

function Loading() {
  return (
    <div className="flex items-center gap-2 py-12 text-[var(--text-secondary)]">
      <div className="h-4 w-4 animate-spin rounded-full border-2 border-[var(--accent)] border-t-transparent" />
      加载中...
    </div>
  )
}

function ErrorMsg({ msg }: { msg: string }) {
  return (
    <div className="rounded-lg border border-red-500/20 bg-red-500/10 px-4 py-3 text-sm text-red-400">
      {msg}
    </div>
  )
}
