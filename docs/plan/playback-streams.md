# 播放与转码状态

对应 `docs/todo.md` 播放与转码状态查看。只读快照，不写观看历史，这页也不能停转码。

## 1. 页面

设置子项「播放状态」，路由 `/settings/streams`。页头对齐观影偏好页。卡片按窗口宽度排列，与 Kyoo 相同：小于 768px 一行 1 张，768px 起一行 2 张，1280px 起一行 3 张。挂载后每 5 秒拉一次，离开页面停止。

每张卡片一个还在内存里的文件：

| 区域 | 内容 |
| --- | --- |
| 标题 | 左侧播放按钮，进入 `/play/{collection}/{相对路径}`，与 `playPath` 相同。右侧文件名，`path.Base(相对路径)`，比下面的字段明显一号 |
| 位置 | `collection：` 集合名、`path：` 相对路径，各一行 |
| 观众 | 一个 `clientId` 一行：用户名、`视频画质 / 音频画质`、`当前时间/总时长`。没有头像 |
| 视频转码 | `#轨号 画质`，下面一条按片长比例的进度条。绿色是已缓存分片，琥珀色是正在转的窗口。有进度的观众用用户名标在对应位置 |
| 音频转码 | 与视频相同 |
| 图例 | 已缓存、正在转 |
| 分隔 | 文件信息和观众之间、观众和转码之间各一条横线。视频转码和音频转码之间不加 |

对照 Kyoo 的一张卡片。它有海报、播放按钮和头像。片名和进度是示例。

![Kyoo 播放状态卡片](../images/kyoo-streams-card.png)

Apollo 卡片内容如下。宽屏并排，窄屏才上下叠。片名和进度是示例。

![播放状态卡片](../images/playback-streams-card.png)

- 同一用户两个标签页是两行，用户名相同，进度条上各标一次。
- 还没拉到分片时保留观众行和已有画质，不显示时间，进度条上不标名字。
- 没有观众时写「没有正在观看的人」。
- 没有转码轨时写「无」。
- 没有任何播放时写「当前没有正在播放的文件」。

## 2. 接口

`GET /api/settings/streams`，挂在 `protected`。登录用户都能看全站，没有单独的管理员角色。

`PlaybackService.ListRunningStreams` 返回 `[]PlaybackStreamStatusResult`。handler 再按本批 `userId` 查一次用户名填进去。查不到时用十进制 id。

```go
type PlaybackStreamStatusResult struct {
	Name       string                           `json:"name"`
	Collection string                           `json:"collection"`
	Path       string                           `json:"path"`
	Duration   float64                          `json:"duration"`
	Videos     []PlaybackTranscodeStatusResult  `json:"videos"`
	Audios     []PlaybackTranscodeStatusResult  `json:"audios"`
	Viewers    []PlaybackViewerStatusResult     `json:"viewers"`
}

type PlaybackTranscodeStatusResult struct {
	Index   uint32                     `json:"index"`
	Quality string                     `json:"quality"`
	Heads   []PlaybackHeadRangeResult  `json:"heads"`
}

type PlaybackHeadRangeResult struct {
	Start     float64 `json:"start"` // 秒
	End       float64 `json:"end"`
	StartHead int32   `json:"startHead"`
	EndHead   int32   `json:"endHead"`
	IsRunning bool    `json:"isRunning"`
}

type PlaybackViewerStatusResult struct {
	ClientID string                      `json:"clientId"` // 只做列表 key，页面不展示
	UserID   uint64                      `json:"-"`
	Username string                      `json:"username"`
	Progress *float64                    `json:"progress"` // 秒，没有分片时为 null
	Video    *PlaybackViewerTrackResult  `json:"video"`
	Audio    *PlaybackViewerTrackResult  `json:"audio"`
}

type PlaybackViewerTrackResult struct {
	Index   uint32 `json:"index"`
	Quality string `json:"quality"`
	Head    int32  `json:"head"`
}
```

标题、集合、相对路径、排序和当前时间：

- 标题、集合、相对路径取 `FileStream.Info`。
- 音视频都没有、也没有观众的 `FileStream` 不返回。
- 按集合名、相对路径排序。
- 观众按用户名、`clientId` 排序。
- 轨按 index、画质排序。
- 当前时间取视频分片对应的关键帧秒数；没有视频分片时用音频分片。
- 不读 `video_view_history`。

## 3. 和用户挂钩

播放路由已经过 `RequireToken`，同源分片请求会带上 `apollo_token`。`GetPlaybackBaseParams` 增加 `UserID`。`PlaybackQuery.BaseParams` 接收这个 id，五处播放 handler 传入 `mid.UserID(c)`。不放进 m3u8 query。

`ClientInfo` 增加 `userID`。同一 `clientId`、同一 sha 的后续上报如果 `userID` 为 0，沿用上一次。

用户名不在分片请求里查。`UserRepository` 增加按 id 批量读取，`UserService` 增加对应方法，只在这次列表里用。

## 4. 快照

`Tracker` 增加 `SnapshotClients`，走单独 channel。处理 `clientChan` 之前先排空积压的快照，避免被分片上报堵住。

转码区间与 Kyoo `listHeadRanges` 相同：

- 未删除的 `Head`：起点是 `head.segment` 的关键帧，终点是窗口末尾。ffmpeg 进程还在则 `IsRunning` 为 true。
- 已就绪的连续分片合成一段，`IsRunning` 为 false。

轨号和画质用 `VideoStream` / `AudioStream` 上已有的 index 和 quality。`Values()` 足够，不读 cmap 内部字段。

## 5. 测试

- `GET /api/settings/streams` 必须有端到端接口测试，放在 `test/e2e`，用 `make e2e` 跑，不放进 `video-server`。
- 未登录为 401。
- 登录并开始播放后，响应包含文件名、集合、相对路径、观众用户名、画质、进度秒数，以及正在转和已缓存两段区间。
- tracker 单测：同文件后续上报 `userID` 为 0 时保留原用户；快照能返回当前观众。
- 页面必须在浏览器里核对：播放按钮进入对应播放页，三段分隔线，观众和转码条，窄屏一行一张、宽屏并排。

不做海报、从头像、停转码，也不把观看历史的进度画到条上。只有播放按钮能进播放页。
