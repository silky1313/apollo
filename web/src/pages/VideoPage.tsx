import { useEffect, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { fetchCollections, fetchFiles } from '../api'
import { FileList } from '../components/FileList'
import { CollectionGrid } from '../components/CollectionGrid'
import { Breadcrumb } from '../components/Breadcrumb'
import type { Collection, FileItem } from '../types'
import { isVideo } from '../utils/format'
import { playPath, videosPath } from '../utils/route'

export function VideoPage() {
  const params = useParams()
  const collection = params.collection ?? ''
  const path = params['*'] ?? ''
  const navigate = useNavigate()
  const [collections, setCollections] = useState<Collection[]>([])
  const [files, setFiles] = useState<FileItem[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    let cancelled = false
    setLoading(true)
    setError('')
    const load = async () => {
      if (collection) {
        const data = await fetchFiles(collection, path)
        if (!cancelled) setFiles(data)
      } else {
        const data = await fetchCollections()
        if (!cancelled) setCollections(data)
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
  }, [collection, path])

  const handleClick = (file: FileItem) => {
    if (file.isDir) {
      navigate(videosPath(collection, file.path))
    } else if (isVideo(file.name)) {
      navigate(playPath(collection, file.path))
    }
  }

  const handleTitle = () => {
    if (path) {
      navigate(videosPath(collection))
      return
    }
    navigate('/videos')
  }

  return (
    <div className="p-6">
      {collection ? (
        <button type="button" onClick={handleTitle} className="mb-4 text-left text-2xl font-bold">
          {collection}
        </button>
      ) : (
        <h1 className="mb-4 text-2xl font-bold">电影</h1>
      )}
      {collection && <Breadcrumb path={path} onNavigate={(rel) => navigate(videosPath(collection, rel))} />}
      {loading && <Loading />}
      {error && <ErrorMsg msg={error} />}
      {!loading &&
        !error &&
        (collection ? (
          <FileList files={files} onClick={handleClick} />
        ) : (
          <CollectionGrid items={collections} onClick={(name) => navigate(videosPath(name))} />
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
