import assert from 'node:assert/strict'
import test from 'node:test'

import { catalogValue, localeKeys, t, useLocaleStore } from './index'

function placeholders(text: string): string[] {
  return [...text.matchAll(/\{(\w+)\}/g)].map((match) => match[1]).sort()
}

test('zh and en catalogs share the same keys', () => {
  assert.deepEqual(localeKeys('zh'), localeKeys('en'))
})

test('interpolation placeholders match across locales', () => {
  for (const key of localeKeys('zh')) {
    const zh = catalogValue('zh', key) ?? ''
    const en = catalogValue('en', key) ?? ''
    assert.deepEqual(placeholders(zh), placeholders(en), key)
  }
})

test('t interpolates variables in the active locale', () => {
  useLocaleStore.getState().setLocale('zh')
  assert.equal(t('agent.toolCalls', { count: 2 }), '2 次工具调用')
  useLocaleStore.getState().setLocale('en')
  assert.equal(t('agent.toolCalls', { count: 2 }), '2 tool calls')
  useLocaleStore.getState().setLocale('zh')
})
