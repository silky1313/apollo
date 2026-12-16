import assert from 'node:assert/strict'
import test from 'node:test'

import { playPath } from './route'

test('playPath encodes collection and each path segment', () => {
  assert.equal(playPath('电影', '科幻/沙丘2.mkv'), '/play/%E7%94%B5%E5%BD%B1/%E7%A7%91%E5%B9%BB/%E6%B2%99%E4%B8%982.mkv')
  assert.equal(playPath('movies', 'a b/c.mkv'), '/play/movies/a%20b/c.mkv')
  assert.equal(playPath('movies', ''), '/play/movies')
})
