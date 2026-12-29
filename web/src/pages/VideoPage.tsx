import { useEffect, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { m } from 'motion/react'
import { fetchFiles, fetchVideoCollections } from '../api'
import { Breadcrumb } from '../components/Breadcrumb'
import { FileList } from '../components/FileList'
import { LibrarySearch } from '../components/LibrarySearch'
import { FAST_TRANSITION } from '../components/Motion'
import { VideoCollectionGrid } from '../components/VideoCollectionGrid'
import type { FileItem, VideoCollection } from '../types'
import { isVideo } from '../utils/format'
import { playPath, videosPath } from '../utils/route'
import { useI18n } from '../i18n'

export function VideoPage() {
  const params = useParams()
  const videoCollection = params.collection ?? ''
  const path = params['*'] ?? ''
  const navigate = useNavigate()
  const [videoCollections, setVideoCollections] = useState<VideoCollection[]>([])
  const [files, setFiles] = useState<FileItem[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const { t } = useI18n()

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
        if (!cancelled) setError(t('library.loadFailed'))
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
    <div className="mx-auto w-full max-w-5xl px-6 py-8 sm:px-12 sm:py-10">
      <header className="mb-8 flex flex-wrap items-start justify-between gap-4">
        <div className="min-w-0">
          {videoCollection ? (
            <button
              type="button"
              onClick={handleTitle}
              className="block max-w-full truncate text-left text-[26px] font-semibold leading-tight tracking-[-0.02em] text-[var(--text-primary)] transition-opacity hover:opacity-75"
            >
              {videoCollection}
            </button>
          ) : (
            <h1 className="text-[26px] font-semibold leading-tight tracking-[-0.02em] text-[var(--text-primary)]">
              {t('library.title')}
            </h1>
          )}
          {videoCollection && (
            <Breadcrumb path={path} onNavigate={(rel) => navigate(videosPath(videoCollection, rel))} />
          )}
        </div>
        <LibrarySearch />
      </header>

      {loading && <Loading />}
      {error && <ErrorMsg msg={error} />}
      {!loading && !error && (
        <m.div
          key={`${videoCollection}/${path}`}
          initial={{ opacity: 0, y: 6 }}
          animate={{ opacity: 1, y: 0 }}
          transition={FAST_TRANSITION}
        >
          {videoCollection ? (
            <FileList files={files} onClick={handleClick} />
          ) : (
            <VideoCollectionGrid items={videoCollections} onClick={(name) => navigate(videosPath(name))} />
          )}
        </m.div>
      )}
    </div>
  )
}

function Loading() {
  const { t } = useI18n()
  return (
    <div className="flex items-center gap-2.5 border-t border-[var(--border-hairline)] py-12 text-[13px] text-[var(--text-tertiary)]">
      <div className="h-3.5 w-3.5 animate-spin rounded-full border-[1.5px] border-[var(--border-strong)] border-t-[var(--text-primary)]" />
      <span>{t('common.loading')}</span>
    </div>
  )
}

function ErrorMsg({ msg }: { msg: string }) {
  return (
    <div className="rounded-[10px] border border-[var(--border-hairline)] bg-[var(--bg-subtle)] px-4 py-3 text-[13px] text-[var(--status-danger)]">
      {msg}
    </div>
  )
}
