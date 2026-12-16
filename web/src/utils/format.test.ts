import assert from 'node:assert/strict'
import test from 'node:test'

import { formatClock } from './format'

test('formatClock shows m:ss and h:mm:ss', () => {
  assert.equal(formatClock(0), '0:00')
  assert.equal(formatClock(2538), '42:18')
  assert.equal(formatClock(724), '12:04')
  assert.equal(formatClock(6502), '1:48:22')
  assert.equal(formatClock(3760), '1:02:40')
  assert.equal(formatClock(9970), '2:46:10')
})
