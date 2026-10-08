import assert from "node:assert/strict"
import test from "node:test"

import { buildMoviePrompt } from "../src/prompt.ts"

test("appends library context", () => {
  const prompt = buildMoviePrompt("用户的视频库包含以下文件：")
  assert.match(prompt, /电影推荐助手/)
  assert.match(prompt, /用户的视频库包含以下文件：/)
})
