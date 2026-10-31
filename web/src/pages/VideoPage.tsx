import { useState, useCallback } from 'react'
import { fetchCollections, fetchFiles } from '../api'
import { FileList } from '../components/FileList'
import { CollectionGrid } from '../components/CollectionGrid'
import { Breadcrumb } from '../components/Breadcrumb'
import type { Collection, FileItem } from '../types'
import { isVideo } from '../utils/format'

interface VideoPageProps {
  onPlayVideo: (collection: string, path: string) => void
}

export function VideoPage({ onPlayVideo }: VideoPageProps) {
  const [collection, setCollection] = useState('')
  const [path, setPath] = useState('')
  const [collections, setCollections] = useState<Collection[]>([])
  const [files, setFiles] = useState<FileItem[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [initialized, setInitialized] = useState(false)

  const loadCollections = useCallback(async () => {
    setLoading(true)
    setError('')
    try {
      setCollections(await fetchCollections())
      setCollection('')
      setPath('')
    } catch {
      setError('加载失败，请检查后端服务是否启动')
    } finally {
      setLoading(false)
    }
  }, [])

  const loadFiles = useCallback(
    async (collectionName: string, relPath: string) => {
      setLoading(true)
      setError('')
      try {
        setFiles(await fetchFiles(collectionName, relPath))
        setCollection(collectionName)
        setPath(relPath)
      } catch {
        setError('加载失败，请检查后端服务是否启动')
      } finally {
        setLoading(false)
      }
    },
    [],
  )

  if (!initialized) {
    setInitialized(true)
    loadCollections()
  }

  const handleClick = (file: FileItem) => {
    if (file.isDir) {
      loadFiles(collection, file.path)
    } else if (isVideo(file.name)) {
      onPlayVideo(collection, file.path)
    }
  }

  const handleTitle = () => {
    if (path) {
      loadFiles(collection, '')
      return
    }
    loadCollections()
  }

  return (
    <div className="p-6">
      {collection ? (
        <button
          type="button"
          onClick={handleTitle}
          className="mb-4 text-left text-2xl font-bold"
        >
          {collection}
        </button>
      ) : (
        <h1 className="mb-4 text-2xl font-bold">电影</h1>
      )}
      {collection && (
        <Breadcrumb
          path={path}
          onNavigate={(rel) => loadFiles(collection, rel)}
        />
      )}
      {loading && <Loading />}
      {error && <ErrorMsg msg={error} />}
      {!loading &&
        !error &&
        (collection ? (
          <FileList files={files} onClick={handleClick} />
        ) : (
          <CollectionGrid
            items={collections}
            onClick={(name) => loadFiles(name, '')}
          />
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
  return (
    <div className="rounded-lg border border-red-500/20 bg-red-500/10 px-4 py-3 text-sm text-red-400">
      {msg}
    </div>
  )
}
