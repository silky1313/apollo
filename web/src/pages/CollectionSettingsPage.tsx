import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { AnimatePresence, m } from 'motion/react'
import {
  createVideoCollection,
  deleteVideoCollection,
  fetchVideoCollectionDetails,
  updateVideoCollection,
} from '../api'
import { FolderIcon, PlusIcon } from '../components/Icons'
import { EASE_OUT, MODAL_TRANSITION, TAP_BUTTON } from '../components/Motion'
import type { VideoCollectionDetails } from '../types'
import { useI18n } from '../i18n'

function errorMessage(error: unknown, fallback: string): string {
  return error instanceof Error && error.message ? error.message : fallback
}

export function CollectionSettingsPage() {
  const { t } = useI18n()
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

  const editorOpen = creating || editingId !== null
  const busy = saving || deleting

  const load = useCallback(async () => {
    setLoading(true)
    setError('')
    try {
      setVideoCollections(await fetchVideoCollectionDetails())
    } catch (err) {
      setError(errorMessage(err, t('api.loadCollectionsFailed')))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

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
      setFormError(t('settings.required'))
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
      setFormError(errorMessage(err, creating ? t('api.createCollectionFailed') : t('api.saveCollectionFailed')))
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
      setDeleteError(errorMessage(err, t('api.deleteCollectionFailed')))
    } finally {
      setDeleting(false)
    }
  }

  return (
    <div className="mx-auto w-full max-w-[840px] px-6 py-8 sm:px-12 sm:py-10">
      <div className="mb-8 flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="text-[26px] font-semibold tracking-[-0.02em] text-[var(--text-primary)]">{t('settings.collectionsTitle')}</h1>
          <p className="mt-1 text-[13px] text-[var(--text-secondary)]">{t('settings.collectionsHint')}</p>
        </div>
        <m.button
          type="button"
          whileTap={editorOpen || busy ? undefined : TAP_BUTTON}
          onClick={startCreate}
          disabled={editorOpen || busy}
          className="inline-flex h-9 items-center gap-1.5 rounded-lg bg-[var(--accent)] px-3.5 text-[13px] font-medium text-[var(--accent-fg)] transition-colors hover:bg-[var(--accent-hover)] disabled:opacity-50"
        >
          <PlusIcon className="h-3.5 w-3.5 shrink-0" />
          {t('settings.addCollection')}
        </m.button>
      </div>

      <AnimatePresence initial={false}>
        {editorOpen && (
          <m.div
            key="collection-editor"
            initial={{ opacity: 0, height: 0 }}
            animate={{ opacity: 1, height: 'auto' }}
            exit={{ opacity: 0, height: 0 }}
            transition={{ duration: 0.2, ease: EASE_OUT }}
            className="overflow-hidden"
          >
            <form
              onSubmit={handleSubmit}
              className="mb-6 rounded-[10px] border border-[var(--border-hairline)] bg-[var(--bg-subtle)] p-5"
            >
              <h2 className="mb-4 text-[14px] font-semibold text-[var(--text-primary)]">
                {creating ? t('settings.addCollection') : t('settings.editCollection')}
              </h2>
              <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]">
                <label className="block">
                  <span className="mb-1.5 block text-[12px] font-medium text-[var(--text-secondary)]">{t('settings.name')}</span>
                  <input
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    autoFocus
                    required
                    maxLength={128}
                    disabled={saving}
                    placeholder={t('settings.namePlaceholder')}
                    className="h-9 w-full rounded-lg border border-[var(--border-strong)] bg-[var(--bg-secondary)] px-3 text-[13px] text-[var(--text-primary)] outline-none transition-colors placeholder:text-[var(--text-tertiary)] focus:border-[var(--accent-blue)] focus:bg-[var(--bg-primary)] disabled:opacity-50"
                  />
                </label>
                <label className="block">
                  <span className="mb-1.5 block text-[12px] font-medium text-[var(--text-secondary)]">{t('settings.path')}</span>
                  <input
                    value={path}
                    onChange={(e) => setPath(e.target.value)}
                    required
                    disabled={saving}
                    placeholder={t('settings.pathPlaceholder')}
                    className="h-9 w-full rounded-lg border border-[var(--border-strong)] bg-[var(--bg-secondary)] px-3 font-mono text-[13px] text-[var(--text-primary)] outline-none transition-colors placeholder:text-[var(--text-tertiary)] focus:border-[var(--accent-blue)] focus:bg-[var(--bg-primary)] disabled:opacity-50"
                  />
                </label>
              </div>
              <p className="mt-2.5 text-[12px] text-[var(--text-tertiary)]">{t('settings.pathHint')}</p>
              {formError && (
                <div className="mt-3 rounded-lg border border-red-500/20 bg-red-500/5 px-3 py-2 text-[12px] text-[var(--status-danger)]">
                  {formError}
                </div>
              )}
              <div className="mt-4 flex flex-wrap justify-end gap-2">
                <button
                  type="button"
                  onClick={closeEditor}
                  disabled={saving}
                  className="h-8 rounded-lg border border-[var(--border-strong)] px-3.5 text-[13px] font-medium text-[var(--text-secondary)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] disabled:opacity-50"
                >
                  {t('settings.cancel')}
                </button>
                <m.button
                  type="submit"
                  whileTap={saving || !name.trim() || !path.trim() ? undefined : TAP_BUTTON}
                  disabled={saving || !name.trim() || !path.trim()}
                  className="h-8 rounded-lg bg-[var(--accent)] px-3.5 text-[13px] font-medium text-[var(--accent-fg)] transition-colors hover:bg-[var(--accent-hover)] disabled:opacity-50"
                >
                  {saving ? t('settings.saving') : creating ? t('settings.add') : t('settings.save')}
                </m.button>
              </div>
            </form>
          </m.div>
        )}
      </AnimatePresence>

      {loading && (
        <div className="flex items-center gap-2.5 py-14 text-[13px] text-[var(--text-secondary)]">
          <div className="h-4 w-4 animate-spin rounded-full border-[1.5px] border-[var(--border-strong)] border-t-[var(--text-primary)]" />
          {t('common.loading')}
        </div>
      )}

      {!loading && error && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-[10px] border border-red-500/20 bg-red-500/5 px-4 py-3 text-[13px] text-[var(--status-danger)]">
          <span>{error}</span>
          <button type="button" onClick={() => void load()} className="shrink-0 font-medium hover:underline">
            {t('common.retry')}
          </button>
        </div>
      )}

      {!loading && !error && videoCollections.length === 0 && !editorOpen && (
        <div className="flex flex-col items-center justify-center rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-subtle)] py-16 text-center">
          <FolderIcon className="mb-3 h-7 w-7 text-[var(--text-tertiary)]" />
          <div className="text-[14px] font-medium text-[var(--text-secondary)]">{t('settings.emptyCollections')}</div>
          <div className="mt-1 text-[12px] text-[var(--text-tertiary)]">{t('settings.emptyCollectionsHint')}</div>
        </div>
      )}

      {!loading && !error && videoCollections.length > 0 && (
        <ul className="divide-y divide-[var(--border-hairline)] border-y border-[var(--border-hairline)]">
          {videoCollections.map((item) => {
            const isEditing = editingId === item.id
            return (
              <li
                key={item.id}
                className={`relative flex flex-col gap-3 py-4 transition-colors sm:flex-row sm:items-center sm:justify-between ${
                  isEditing ? 'bg-[var(--bg-subtle)] px-3.5' : 'px-1 hover:bg-[var(--bg-subtle)]'
                }`}
              >
                {isEditing && (
                  <span
                    className="absolute bottom-2.5 left-0 top-2.5 w-[2px] rounded-full bg-[var(--accent-blue)]"
                    aria-hidden
                  />
                )}
                <div className="min-w-0 flex-1">
                  <div className="truncate text-[14px] font-medium text-[var(--text-primary)]" title={item.name}>
                    {item.name}
                  </div>
                  <div className="mt-0.5 break-all font-mono text-[12px] text-[var(--text-tertiary)]">{item.path}</div>
                </div>
                <div className="flex shrink-0 items-center gap-1.5">
                  <button
                    type="button"
                    onClick={() => startEdit(item)}
                    disabled={editorOpen || busy}
                    className="h-8 rounded-md border border-[var(--border-hairline)] px-2.5 text-[12px] font-medium text-[var(--text-secondary)] transition-colors hover:border-[var(--border-strong)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] disabled:opacity-50"
                  >
                    {t('settings.edit')}
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      setDeleteError('')
                      setPendingDelete(item)
                    }}
                    disabled={editorOpen || busy}
                    className="h-8 rounded-md px-2.5 text-[12px] font-medium text-[var(--status-danger)] transition-colors hover:bg-red-500/10 disabled:opacity-50"
                  >
                    {t('settings.delete')}
                  </button>
                </div>
              </li>
            )
          })}
        </ul>
      )}

      <AnimatePresence>
        {pendingDelete && (
          <m.div
            key="delete-dialog-backdrop"
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.14 }}
            className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4 backdrop-blur-[1px]"
            onClick={() => !deleting && setPendingDelete(null)}
          >
            <m.div
              key="delete-dialog-panel"
              role="alertdialog"
              aria-modal="true"
              aria-labelledby="delete-video-collection-title"
              initial={{ opacity: 0, scale: 0.96, y: 6 }}
              animate={{ opacity: 1, scale: 1, y: 0 }}
              exit={{ opacity: 0, scale: 0.97, y: 4 }}
              transition={MODAL_TRANSITION}
              className="w-full max-w-sm rounded-xl border border-[var(--border-strong)] bg-[var(--bg-primary)] p-6 shadow-xl"
              onClick={(e) => e.stopPropagation()}
            >
              <h2 id="delete-video-collection-title" className="text-[15px] font-semibold text-[var(--text-primary)]">
                {t('settings.deleteTitle')}
              </h2>
              <p className="mt-2 text-[13px] leading-relaxed text-[var(--text-secondary)]">
                {t('settings.deleteConfirm', { name: pendingDelete.name })}
              </p>
              <p className="mt-3 break-all rounded-md border border-[var(--border-hairline)] bg-[var(--bg-subtle)] px-2.5 py-1.5 font-mono text-[12px] text-[var(--text-tertiary)]">
                {pendingDelete.path}
              </p>
              {deleteError && (
                <div className="mt-3 rounded-lg border border-red-500/20 bg-red-500/5 px-3 py-2 text-[12px] text-[var(--status-danger)]">
                  {deleteError}
                </div>
              )}
              <div className="mt-5 flex flex-wrap justify-end gap-2">
                <button
                  type="button"
                  onClick={() => setPendingDelete(null)}
                  disabled={deleting}
                  className="h-8 rounded-lg border border-[var(--border-strong)] px-3.5 text-[13px] font-medium text-[var(--text-secondary)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] disabled:opacity-50"
                >
                  {t('settings.cancel')}
                </button>
                <m.button
                  type="button"
                  whileTap={deleting ? undefined : TAP_BUTTON}
                  onClick={() => void handleDelete()}
                  disabled={deleting}
                  className="h-8 rounded-lg bg-[var(--status-danger)] px-3.5 text-[13px] font-medium text-white transition-colors hover:bg-[var(--status-danger-hover)] disabled:opacity-50"
                >
                  {deleting ? t('settings.deleting') : t('settings.confirmDelete')}
                </m.button>
              </div>
            </m.div>
          </m.div>
        )}
      </AnimatePresence>
    </div>
  )
}
