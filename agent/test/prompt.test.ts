import assert from "node:assert/strict"
import test from "node:test"

import { buildMoviePrompt } from "../src/agent/prompt.ts"

test("states role and tool rules", () => {
  const prompt = buildMoviePrompt()
  assert.match(prompt, /电影推荐助手/)
  assert.match(prompt, /get_watch_history/)
  assert.match(prompt, /search_videos/)
  assert.match(prompt, /正在看/)
  assert.match(prompt, /已看完/)
  assert.match(prompt, /点开未看/)
  assert.doesNotMatch(prompt, /用户的视频库包含/)
})
