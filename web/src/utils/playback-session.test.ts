import assert from 'node:assert/strict'
import test, { mock } from 'node:test'

import { watchPlayback, type PlaybackReport } from './playback-session'

class FakeMedia extends EventTarget {
  duration = 3600
  paused = false
  seekableEnd = 3600
  assignments: number[] = []
  private time: number

  constructor(at = 0) {
    super()
    this.time = at
  }

  get currentTime(): number {
    return this.time
  }

  set currentTime(value: number) {
    this.assignments.push(value)
    this.time = value
    this.dispatchEvent(new Event('seeking'))
    this.dispatchEvent(new Event('seeked'))
  }

  get seekable() {
    return {
      length: this.seekableEnd > 0 ? 1 : 0,
      end: () => this.seekableEnd,
    }
  }

  // 解码器把播放头往前推。这不是续播逻辑，也不是用户拖动。
  advance(to: number) {
    this.time = to
    this.dispatchEvent(new Event('progress'))
  }
}

function reportsOf(media: FakeMedia, resumeSec: number) {
  const reports: PlaybackReport[] = []
  const watch = watchPlayback(media, {
    resumeSec,
    getMediaDuration: () => media.duration,
    onReport: (report) => reports.push(report),
  })
  return { reports, watch }
}

test('continuous playback keeps the playhead moving and reports it', () => {
  mock.timers.enable({ apis: ['setInterval'] })
  try {
    const media = new FakeMedia(30)
    const { reports, watch } = reportsOf(media, 30)

    for (let time = 31; time <= 40; time++) media.advance(time)
    mock.timers.tick(5000)
    for (let time = 41; time <= 48; time++) media.advance(time)
    mock.timers.tick(5000)

    assert.deepEqual(media.assignments, [])
    assert.equal(media.paused, false)
    assert.deepEqual(
      reports.map((report) => report.positionSec),
      [40, 48],
    )
    assert.equal(reports[0].durationSec, 3600)
    assert.equal(reports[0].ended, false)
    assert.ok(reports[1].positionSec > reports[0].positionSec)

    watch.stop()
    assert.equal(reports.at(-1)?.keepalive, true)
    assert.equal(reports.at(-1)?.positionSec, 48)
  } finally {
    mock.timers.reset()
  }
})

test('seeking continues playback from the new position', () => {
  mock.timers.enable({ apis: ['setInterval'] })
  try {
    const media = new FakeMedia(30)
    const { reports, watch } = reportsOf(media, 30)

    media.advance(36)
    media.currentTime = 200
    media.advance(206)
    mock.timers.tick(5000)

    assert.deepEqual(media.assignments, [200])
    assert.equal(media.paused, false)
    assert.equal(reports.at(-1)?.positionSec, 206)

    media.currentTime = 15
    media.advance(18)
    mock.timers.tick(5000)

    assert.deepEqual(media.assignments, [200, 15])
    assert.equal(media.paused, false)
    assert.equal(reports.at(-1)?.positionSec, 18)

    watch.releaseResume()
    media.currentTime = 0
    media.advance(3)
    mock.timers.tick(5000)

    assert.deepEqual(media.assignments, [200, 15, 0])
    assert.equal(media.currentTime, 3)
    assert.equal(reports.at(-1)?.positionSec, 3)
    watch.stop()
  } finally {
    mock.timers.reset()
  }
})

test('a seek before the resume point is reachable is not pulled back', () => {
  mock.timers.enable({ apis: ['setInterval'] })
  try {
    const media = new FakeMedia(0)
    media.seekableEnd = 10
    const { reports, watch } = reportsOf(media, 120)

    assert.deepEqual(media.assignments, [])
    media.currentTime = 80
    media.seekableEnd = 3600
    media.advance(80)
    media.advance(90)
    mock.timers.tick(5000)

    assert.deepEqual(media.assignments, [80])
    assert.equal(media.paused, false)
    assert.equal(media.currentTime, 90)
    assert.equal(reports.at(-1)?.positionSec, 90)
    watch.stop()
  } finally {
    mock.timers.reset()
  }
})