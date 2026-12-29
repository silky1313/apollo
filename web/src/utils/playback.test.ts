import assert from 'node:assert/strict'
import test from 'node:test'

import type { MediaSubtitle } from '../types'
import {
  isAssSubtitle,
  isBitmapSubtitle,
  isCanvasSubtitle,
  isPlayableSubtitle,
  playbackHlsJsConfig,
  playbackMasterUrl,
  reportDuration,
  seekTarget,
  subtitleLabel,
  subtitleVttUrl,
  toggleSubtitle,
  writeCueOffset,
  type PlayableSubtitle,
} from './playback'

const track = (patch: Partial<MediaSubtitle> = {}): PlayableSubtitle => {
  const item = subtitle(patch)
  if (!item.link) throw new Error('subtitle link')
  return { ...item, link: item.link }
}

const subtitle = (patch: Partial<MediaSubtitle>): MediaSubtitle => ({
  title: null,
  language: null,
  codec: 'subrip',
  extension: 'srt',
  isDefault: false,
  isForced: false,
  isHearingImpaired: false,
  isExternal: true,
  link: '/api/videos/playback/subtitle/ext-a.srt?collection=电影&path=a.mkv',
  ...patch,
})

test('master url carries collection, path, and client id', () => {
  const url = playbackMasterUrl('电影', 'demo/a.mkv', '550e8400-e29b-41d4-a716-446655440000')
  const parsed = new URL(url, 'http://local')
  assert.equal(parsed.pathname, '/api/videos/playback/master.m3u8')
  assert.equal(parsed.searchParams.get('collection'), '电影')
  assert.equal(parsed.searchParams.get('path'), 'demo/a.mkv')
  assert.equal(parsed.searchParams.get('clientId'), '550e8400-e29b-41d4-a716-446655440000')
})

test('hls config keeps partial event playlists out of infinite live duration', () => {
  const initial = playbackHlsJsConfig(0)
  assert.equal(initial.liveDurationInfinity, false)
  assert.equal('startPosition' in initial, false)

  const resumed = playbackHlsJsConfig(120)
  assert.equal(resumed.liveDurationInfinity, false)
  assert.equal(resumed.startPosition, 120)
})

test('subtitle vtt url requests webvtt and keeps the resource query', () => {
  const url = subtitleVttUrl('/api/videos/playback/subtitle/0.srt?collection=电影&path=demo%2Fa.mkv')
  const parsed = new URL(url, 'http://local')
  assert.equal(parsed.pathname, '/api/videos/playback/subtitle/0.srt')
  assert.equal(parsed.searchParams.get('format'), 'vtt')
  assert.equal(parsed.searchParams.get('collection'), '电影')
  assert.equal(parsed.searchParams.get('path'), 'demo/a.mkv')
})

test('playable subtitles are text tracks or pgs bitmaps with a link', () => {
  assert.equal(isPlayableSubtitle(subtitle({})), true)
  assert.equal(isPlayableSubtitle(subtitle({ extension: 'ass', codec: 'ass' })), true)
  assert.equal(isPlayableSubtitle(subtitle({ extension: 'sup', codec: 'hdmv_pgs_subtitle' })), true)
  assert.equal(isPlayableSubtitle(subtitle({ extension: 'sup', codec: 'hdmv_pgs_subtitle', link: null })), false)
  assert.equal(isPlayableSubtitle(subtitle({ link: null })), false)
  assert.equal(isBitmapSubtitle(subtitle({ extension: 'sup', codec: 'hdmv_pgs_subtitle' })), true)
  assert.equal(isBitmapSubtitle(subtitle({})), false)
  assert.equal(isAssSubtitle(subtitle({ extension: 'ass', codec: 'ass' })), true)
  assert.equal(isAssSubtitle(subtitle({ extension: 'ssa', codec: 'ssa' })), true)
  assert.equal(isAssSubtitle(subtitle({})), false)
  assert.equal(isCanvasSubtitle(subtitle({ extension: 'ass', codec: 'ass' })), true)
  assert.equal(isCanvasSubtitle(subtitle({ extension: 'sup', codec: 'hdmv_pgs_subtitle' })), true)
  assert.equal(isCanvasSubtitle(subtitle({})), false)
})

test('v toggles the current subtitle and restores it', () => {
  const chinese = track({ title: '中文', language: 'zh', isDefault: true })
  const english = track({ title: 'English', language: 'en', link: '/api/videos/playback/subtitle/en.srt?path=a' })
  const closed = toggleSubtitle([chinese, english], chinese, null)
  assert.equal(closed.shown, null)
  assert.equal(closed.remembered, chinese)
  const reopened = toggleSubtitle([chinese, english], null, closed.remembered)
  assert.equal(reopened.shown, chinese)
  assert.equal(reopened.remembered, chinese)
})

test('opening subtitles falls back to the default, then the first track', () => {
  const chinese = track({ title: '中文', isDefault: true })
  const english = track({ title: 'English', link: '/api/videos/playback/subtitle/en.srt?path=a' })
  assert.equal(toggleSubtitle([english, chinese], null, null).shown, chinese)
  assert.equal(toggleSubtitle([english], null, null).shown, english)
  assert.equal(toggleSubtitle([], null, null).shown, null)
  assert.equal(toggleSubtitle([english], null, chinese).shown, english)
})

test('subtitle label prefers title and language', () => {
  assert.equal(subtitleLabel(subtitle({ title: '中文', language: 'zh-CN', isForced: true })), '中文 · zh-CN · 强制')
  assert.equal(subtitleLabel(subtitle({ title: null, language: null, link: '/api/videos/playback/subtitle/ext-movie.en.srt?path=a' })), 'ext-movie.en.srt')
})

test('seek waits until the playlist covers the resume point', () => {
  assert.equal(seekTarget(1200, 12, 3600), null)
  assert.equal(seekTarget(1200, 1300, 3600), 1200)
  assert.equal(seekTarget(4000, 3600, 3600), 3600)
  assert.equal(seekTarget(30, 0, 3600), null)
})

test('progress duration prefers the probed media duration', () => {
  assert.equal(reportDuration(5400, 8), 5400)
  assert.equal(reportDuration(0, 90), 90)
  assert.equal(reportDuration(Number.NaN, Number.POSITIVE_INFINITY), null)
})

test('subtitle offset rewrites cues from their original times', () => {
  const cue = { startTime: 10, endTime: 12 }
  writeCueOffset(cue, 0.5)
  assert.equal(cue.startTime, 10.5)
  assert.equal(cue.endTime, 12.5)
  writeCueOffset(cue, 1)
  assert.equal(cue.startTime, 11)
  assert.equal(cue.endTime, 13)
  writeCueOffset(cue, 0)
  assert.equal(cue.startTime, 10)
  assert.equal(cue.endTime, 12)
})
