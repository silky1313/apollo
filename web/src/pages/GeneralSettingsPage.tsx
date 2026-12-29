import { LanguageSwitch } from '../components/LanguageSwitch'
import { useI18n } from '../i18n'

export function GeneralSettingsPage() {
  const { t } = useI18n()

  return (
    <div className="mx-auto w-full max-w-[780px] px-6 py-8 sm:px-12 sm:py-10">
      <div className="mb-8">
        <h1 className="text-[26px] font-semibold tracking-[-0.02em] text-[var(--text-primary)]">{t('settings.generalTitle')}</h1>
        <p className="mt-1 text-[13px] text-[var(--text-secondary)]">{t('settings.generalHint')}</p>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-4 border-y border-[var(--border-hairline)] py-5">
        <div>
          <div className="text-[14px] font-medium text-[var(--text-primary)]">{t('settings.language')}</div>
          <p className="mt-1 text-[13px] text-[var(--text-secondary)]">{t('settings.languageHint')}</p>
        </div>
        <LanguageSwitch />
      </div>
    </div>
  )
}
