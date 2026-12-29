import { useI18n } from '../i18n'

export function LanguageSwitch() {
  const { locale, setLocale, t } = useI18n()

  return (
    <div
      className="inline-flex items-center rounded-md border border-[var(--border-hairline)] bg-[var(--bg-primary)] p-0.5"
      role="group"
      aria-label={t('nav.language')}
    >
      <button
        type="button"
        onClick={() => setLocale('zh')}
        className={`rounded px-1.5 py-0.5 text-[11px] transition-colors ${
          locale === 'zh'
            ? 'bg-[var(--bg-active)] font-medium text-[var(--text-primary)]'
            : 'text-[var(--text-tertiary)] hover:text-[var(--text-primary)]'
        }`}
      >
        {t('nav.zh')}
      </button>
      <button
        type="button"
        onClick={() => setLocale('en')}
        className={`rounded px-1.5 py-0.5 text-[11px] transition-colors ${
          locale === 'en'
            ? 'bg-[var(--bg-active)] font-medium text-[var(--text-primary)]'
            : 'text-[var(--text-tertiary)] hover:text-[var(--text-primary)]'
        }`}
      >
        {t('nav.en')}
      </button>
    </div>
  )
}
