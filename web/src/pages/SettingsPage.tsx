import { useCallback, useEffect, useState, type FormEvent } from 'react'
import {
  createVideoCollection,
  deleteVideoCollection,
  fetchUserMemories,
  fetchVideoCollectionDetails,
  updateVideoCollection,
} from '../api'
import type { UserMemory, VideoCollectionDetails } from '../types'

function errorMessage(error: unknown, fallback: string): string {
  return error instanceof Error && error.message ? error.message : fallback
}

export function SettingsPage() {
  const [videoCollections, setVideoCollections] = useState<VideoCollectionDetails[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [creating, setCreating] = useState(false)
  const [editingId, setEditingId] = useState<number | null>(null)
  const [name, setName] = useState('')
  const [path, setPath] = useState('')
  const [formError, setFormError] = useState('')
  const [saving, setSaving] = useState(false)
  const [pendingDelete, setPendingDelete] = useState<VideoCollectionDetails | null>(null)
  const [deleteError, setDeleteError] = useState('')
  const [deleting, setDeleting] = useState(false)
  const [memories, setMemories] = useState<UserMemory[]>([])
  const [memoriesLoading, setMemoriesLoading] = useState(true)
  const [memoriesError, setMemoriesError] = useState('')

  const editorOpen = creating || editingId !== null
  const busy = saving || deleting

  const load = useCallback(async () => {
    setLoading(true)
    setError('')
    try {
      setVideoCollections(await fetchVideoCollectionDetails())
    } catch (err) {
      setError(errorMessage(err, '加载 Video Collection 失败'))
    } finally {
      setLoading(false)
    }
  }, [])

  const loadMemories = useCallback(async () => {
    setMemoriesLoading(true)
    setMemoriesError('')
    try {
      setMemories(await fetchUserMemories())
    } catch (err) {
      setMemoriesError(errorMessage(err, '加载观影偏好失败'))
    } finally {
      setMemoriesLoading(false)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  useEffect(() => {
    void loadMemories()
  }, [loadMemories])

  const closeEditor = () => {
    setCreating(false)
    setEditingId(null)
    setName('')
    setPath('')
    setFormError('')
  }

  const startCreate = () => {
    setCreating(true)
    setEditingId(null)
    setName('')
    setPath('')
    setFormError('')
  }

  const startEdit = (item: VideoCollectionDetails) => {
    setCreating(false)
    setEditingId(item.id)
    setName(item.name)
    setPath(item.path)
    setFormError('')
  }

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
    if (saving) return
    const input = { name: name.trim(), path: path.trim() }
    if (!input.name || !input.path) {
      setFormError('名称和绝对路径不能为空')
      return
    }
    setFormError('')
    setSaving(true)
    try {
      if (creating) {
        await createVideoCollection(input)
      } else if (editingId !== null) {
        await updateVideoCollection(editingId, input)
      } else {
        return
      }
      closeEditor()
      await load()
    } catch (err) {
      setFormError(errorMessage(err, creating ? '新增 Video Collection 失败' : '保存 Video Collection 失败'))
    } finally {
      setSaving(false)
    }
  }

  const handleDelete = async () => {
    if (!pendingDelete || deleting) return
    setDeleteError('')
    setDeleting(true)
    try {
      await deleteVideoCollection(pendingDelete.id)
      if (editingId === pendingDelete.id) closeEditor()
      setPendingDelete(null)
      await load()
    } catch (err) {
      setDeleteError(errorMessage(err, '删除 Video Collection 失败'))
    } finally {
      setDeleting(false)
    }
  }

  return (
    <div className="mx-auto w-full max-w-5xl p-4 sm:p-6">
      <div className="mb-4 flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold">设置</h1>
          <p className="mt-1 text-sm text-[var(--text-secondary)]">管理媒体目录集合，保存后立即生效。</p>
        </div>
        <button
          type="button"
          onClick={startCreate}
          disabled={editorOpen || busy}
          className="rounded-lg bg-[var(--accent)] px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-[var(--accent-hover)] disabled:opacity-50"
        >
          新增 Video Collection
        </button>
      </div>

      {editorOpen && (
        <form onSubmit={handleSubmit} className="mb-4 rounded-2xl border border-black/5 bg-[var(--bg-secondary)] p-4 shadow-sm sm:p-5">
          <h2 className="mb-4 text-base font-medium">{creating ? '新增 Video Collection' : '编辑 Video Collection'}</h2>
          <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]">
            <label className="block">
              <span className="mb-1 block text-xs text-[var(--text-secondary)]">名称</span>
              <input
                value={name}
                onChange={(e) => setName(e.target.value)}
                autoFocus
                required
                maxLength={128}
                disabled={saving}
                placeholder="例如 电影"
                className="w-full rounded-lg border border-black/10 bg-[var(--bg-tertiary)] px-3 py-2 text-sm outline-none focus:border-[var(--accent)] disabled:opacity-50"
              />
            </label>
            <label className="block">
              <span className="mb-1 block text-xs text-[var(--text-secondary)]">绝对路径</span>
              <input
                value={path}
                onChange={(e) => setPath(e.target.value)}
                required
                disabled={saving}
                placeholder="例如 /media/movies"
                className="w-full rounded-lg border border-black/10 bg-[var(--bg-tertiary)] px-3 py-2 text-sm outline-none focus:border-[var(--accent)] disabled:opacity-50"
              />
            </label>
          </div>
          <p className="mt-2 text-xs text-[var(--text-secondary)]">路径须为服务端可访问的现有目录。</p>
          {formError && <div className="mt-3 rounded-lg border border-red-500/20 bg-red-500/10 px-3 py-2 text-xs text-red-500">{formError}</div>}
          <div className="mt-4 flex flex-wrap justify-end gap-2">
            <button
              type="button"
              onClick={closeEditor}
              disabled={saving}
              className="rounded-lg border border-black/10 px-4 py-2 text-sm text-[var(--text-secondary)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] disabled:opacity-50"
            >
              取消
            </button>
            <button
              type="submit"
              disabled={saving || !name.trim() || !path.trim()}
              className="rounded-lg bg-[var(--accent)] px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-[var(--accent-hover)] disabled:opacity-50"
            >
              {saving ? '保存中…' : creating ? '新增' : '保存'}
            </button>
          </div>
        </form>
      )}

      {loading && (
        <div className="flex items-center gap-2 py-12 text-[var(--text-secondary)]">
          <div className="h-4 w-4 animate-spin rounded-full border-2 border-[var(--accent)] border-t-transparent" />
          加载中...
        </div>
      )}

      {!loading && error && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-red-500/20 bg-red-500/10 px-4 py-3 text-sm text-red-400">
          <span>{error}</span>
          <button type="button" onClick={() => void load()} className="shrink-0 font-medium hover:underline">
            重试
          </button>
        </div>
      )}

      {!loading && !error && videoCollections.length === 0 && !editorOpen && (
        <div className="rounded-2xl border border-black/5 bg-[var(--bg-secondary)] py-16 text-center text-[var(--text-secondary)]">
          <div className="mb-2 text-3xl">📁</div>
          <div className="text-sm">暂无 Video Collection</div>
          <div className="mt-1 text-xs">点击「新增 Video Collection」添加媒体目录。</div>
        </div>
      )}

      {!loading && !error && videoCollections.length > 0 && (
        <ul className="space-y-3">
          {videoCollections.map((item) => (
            <li
              key={item.id}
              className={`flex flex-col gap-3 rounded-2xl border border-black/5 bg-[var(--bg-secondary)] px-4 py-3 shadow-sm sm:flex-row sm:items-center sm:px-5 ${
                editingId === item.id ? 'ring-1 ring-[var(--accent)]' : ''
              }`}
            >
              <div className="min-w-0 flex-1">
                <div className="truncate text-sm font-medium" title={item.name}>
                  {item.name}
                </div>
                <div className="mt-0.5 break-all text-sm text-[var(--text-secondary)]">{item.path}</div>
              </div>
              <div className="flex shrink-0 gap-2">
                <button
                  type="button"
                  onClick={() => startEdit(item)}
                  disabled={editorOpen || busy}
                  className="rounded-lg border border-black/10 px-3 py-1.5 text-sm text-[var(--text-secondary)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] disabled:opacity-50"
                >
                  编辑
                </button>
                <button
                  type="button"
                  onClick={() => {
                    setDeleteError('')
                    setPendingDelete(item)
                  }}
                  disabled={editorOpen || busy}
                  className="rounded-lg px-3 py-1.5 text-sm text-red-500 transition-colors hover:bg-red-500/10 disabled:opacity-50"
                >
                  删除
                </button>
              </div>
            </li>
          ))}
        </ul>
      )}

      <section className="mt-8">
        <h2 className="text-lg font-semibold">观影偏好</h2>
        <p className="mt-1 text-sm text-[var(--text-secondary)]">长期偏好记忆，只读展示。</p>

        {memoriesLoading && (
          <div className="flex items-center gap-2 py-12 text-[var(--text-secondary)]">
            <div className="h-4 w-4 animate-spin rounded-full border-2 border-[var(--accent)] border-t-transparent" />
            加载中...
          </div>
        )}

        {!memoriesLoading && memoriesError && (
          <div className="mt-4 flex flex-wrap items-center justify-between gap-3 rounded-lg border border-red-500/20 bg-red-500/10 px-4 py-3 text-sm text-red-400">
            <span>{memoriesError}</span>
            <button type="button" onClick={() => void loadMemories()} className="shrink-0 font-medium hover:underline">
              重试
            </button>
          </div>
        )}

        {!memoriesLoading && !memoriesError && memories.length === 0 && (
          <div className="mt-4 rounded-2xl border border-black/5 bg-[var(--bg-secondary)] py-16 text-center text-[var(--text-secondary)]">
            <div className="text-sm">暂无观影偏好</div>
          </div>
        )}

        {!memoriesLoading && !memoriesError && memories.length > 0 && (
          <ul className="mt-4 space-y-3">
            {memories.map((item) => (
              <li
                key={item.topic}
                className="rounded-2xl border border-black/5 bg-[var(--bg-secondary)] px-4 py-3 shadow-sm sm:px-5"
              >
                <div className="font-mono text-xs text-[var(--text-secondary)]">{item.topic}</div>
                <div className="mt-1 text-sm leading-relaxed">{item.content}</div>
              </li>
            ))}
          </ul>
        )}
      </section>

      {pendingDelete && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4" onClick={() => !deleting && setPendingDelete(null)}>
          <div
            role="alertdialog"
            aria-modal="true"
            aria-labelledby="delete-video-collection-title"
            className="w-full max-w-sm rounded-2xl bg-[var(--bg-secondary)] p-5 shadow-xl"
            onClick={(e) => e.stopPropagation()}
          >
            <h2 id="delete-video-collection-title" className="text-base font-medium">
              删除 Video Collection
            </h2>
            <p className="mt-2 text-sm leading-relaxed text-[var(--text-secondary)]">
              确定删除「{pendingDelete.name}」吗？关联的观看历史将同步删除，此操作不可撤销。
            </p>
            <p className="mt-2 break-all text-xs text-[var(--text-secondary)]">{pendingDelete.path}</p>
            {deleteError && <div className="mt-3 rounded-lg border border-red-500/20 bg-red-500/10 px-3 py-2 text-xs text-red-500">{deleteError}</div>}
            <div className="mt-4 flex flex-wrap justify-end gap-2">
              <button
                type="button"
                onClick={() => setPendingDelete(null)}
                disabled={deleting}
                className="rounded-lg border border-black/10 px-4 py-2 text-sm text-[var(--text-secondary)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] disabled:opacity-50"
              >
                取消
              </button>
              <button
                type="button"
                onClick={() => void handleDelete()}
                disabled={deleting}
                className="rounded-lg bg-red-500 px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-red-600 disabled:opacity-50"
              >
                {deleting ? '删除中…' : '确认删除'}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
