import { useEffect, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { fetchFiles, fetchVideoCollections } from '../api'
import { FileList } from '../components/FileList'
import { LibrarySearch } from '../components/LibrarySearch'
import { VideoCollectionGrid } from '../components/VideoCollectionGrid'
import { Breadcrumb } from '../components/Breadcrumb'
import type { FileItem, VideoCollection } from '../types'
import { isVideo } from '../utils/format'
import { playPath, videosPath } from '../utils/route'

export function VideoPage() {
  const params = useParams()
  const videoCollection = params.collection ?? ''
  const path = params['*'] ?? ''
  const navigate = useNavigate()
  const [videoCollections, setVideoCollections] = useState<VideoCollection[]>([])
  const [files, setFiles] = useState<FileItem[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    let cancelled = false
    setLoading(true)
    setError('')
    const load = async () => {
      if (videoCollection) {
        const data = await fetchFiles(videoCollection, path)
        if (!cancelled) setFiles(data)
      } else {
        const data = await fetchVideoCollections()
        if (!cancelled) setVideoCollections(data)
      }
    }
    load()
      .catch(() => {
        if (!cancelled) setError('加载失败，请检查后端服务是否启动')
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [videoCollection, path])

  const handleClick = (file: FileItem) => {
    if (file.isDir) {
      navigate(videosPath(videoCollection, file.path))
    } else if (isVideo(file.name)) {
      navigate(playPath(videoCollection, file.path))
    }
  }

  const handleTitle = () => {
    if (path) {
      navigate(videosPath(videoCollection))
      return
    }
    navigate('/videos')
  }

  return (
    <div className="p-6">
      <div className="mb-4 flex items-start justify-between gap-4">
        <div className="min-w-0">
          {videoCollection ? (
            <button type="button" onClick={handleTitle} className="text-left text-2xl font-bold">
              {videoCollection}
            </button>
          ) : (
            <h1 className="text-2xl font-bold">电影</h1>
          )}
          {videoCollection && <Breadcrumb path={path} onNavigate={(rel) => navigate(videosPath(videoCollection, rel))} />}
        </div>
        <LibrarySearch />
      </div>
      {loading && <Loading />}
      {error && <ErrorMsg msg={error} />}
      {!loading &&
        !error &&
        (videoCollection ? (
          <FileList files={files} onClick={handleClick} />
        ) : (
          <VideoCollectionGrid items={videoCollections} onClick={(name) => navigate(videosPath(name))} />
        ))}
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
  return <div className="rounded-lg border border-red-500/20 bg-red-500/10 px-4 py-3 text-sm text-red-400">{msg}</div>
}
