import { create } from 'zustand'
import zhApi from './locales/zh/api.json'
import zhAgent from './locales/zh/agent.json'
import zhCommon from './locales/zh/common.json'
import zhLibrary from './locales/zh/library.json'
import zhLogin from './locales/zh/login.json'
import zhPlayer from './locales/zh/player.json'
import zhSettings from './locales/zh/settings.json'
import enApi from './locales/en/api.json'
import enAgent from './locales/en/agent.json'
import enCommon from './locales/en/common.json'
import enLibrary from './locales/en/library.json'
import enLogin from './locales/en/login.json'
import enPlayer from './locales/en/player.json'
import enSettings from './locales/en/settings.json'

export type Locale = 'zh' | 'en'

const STORAGE_KEY = 'apollo.locale'

type Catalog = Record<string, string>

function flatten(prefix: string, value: unknown, out: Catalog) {
  if (typeof value === 'string') {
    out[prefix] = value
    return
  }
  if (!value || typeof value !== 'object') return
  for (const [key, child] of Object.entries(value)) {
    flatten(prefix ? `${prefix}.${key}` : key, child, out)
  }
}

function loadCatalog(parts: Record<string, unknown>): Catalog {
  const catalog: Catalog = {}
  for (const [ns, value] of Object.entries(parts)) flatten(ns === 'common' ? '' : ns, value, catalog)
  return catalog
}

const catalogs: Record<Locale, Catalog> = {
  zh: loadCatalog({
    common: zhCommon,
    login: zhLogin,
    library: zhLibrary,
    player: zhPlayer,
    agent: zhAgent,
    settings: zhSettings,
    api: zhApi,
  }),
  en: loadCatalog({
    common: enCommon,
    login: enLogin,
    library: enLibrary,
    player: enPlayer,
    agent: enAgent,
    settings: enSettings,
    api: enApi,
  }),
}

function detectLocale(): Locale {
  try {
    const saved = localStorage.getItem(STORAGE_KEY)
    if (saved === 'zh' || saved === 'en') return saved
  } catch {
    return 'zh'
  }
  if (typeof navigator !== 'undefined' && navigator.language.toLowerCase().startsWith('zh')) return 'zh'
  if (typeof navigator !== 'undefined' && navigator.language) return 'en'
  return 'zh'
}

function applyDocumentLocale(locale: Locale) {
  if (typeof document === 'undefined') return
  document.documentElement.lang = locale === 'zh' ? 'zh-CN' : 'en'
}

function interpolate(template: string, vars?: Record<string, string | number>): string {
  if (!vars) return template
  return template.replace(/\{(\w+)\}/g, (_, name: string) => String(vars[name] ?? ''))
}

interface LocaleState {
  locale: Locale
  setLocale: (locale: Locale) => void
}

export const useLocaleStore = create<LocaleState>((set) => ({
  locale: detectLocale(),
  setLocale: (locale) => {
    try {
      localStorage.setItem(STORAGE_KEY, locale)
    } catch {
      // 忽略无法写入本地存储的环境。
    }
    applyDocumentLocale(locale)
    set({ locale })
  },
}))

applyDocumentLocale(useLocaleStore.getState().locale)

export function t(key: string, vars?: Record<string, string | number>): string {
  const locale = useLocaleStore.getState().locale
  const template = catalogs[locale][key] ?? catalogs.zh[key] ?? key
  return interpolate(template, vars)
}

export function acceptLanguage(locale = useLocaleStore.getState().locale): string {
  return locale === 'en' ? 'en' : 'zh-CN'
}

export function localeKeys(locale: Locale): string[] {
  return Object.keys(catalogs[locale]).sort()
}

export function catalogValue(locale: Locale, key: string): string | undefined {
  return catalogs[locale][key]
}

export function useI18n() {
  const locale = useLocaleStore((s) => s.locale)
  const setLocale = useLocaleStore((s) => s.setLocale)
  return {
    locale,
    setLocale,
    t: (key: string, vars?: Record<string, string | number>) => {
      const template = catalogs[locale][key] ?? catalogs.zh[key] ?? key
      return interpolate(template, vars)
    },
  }
}
