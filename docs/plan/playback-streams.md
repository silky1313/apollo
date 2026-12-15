# 播放与转码状态

对应 `docs/todo.md` 播放与转码状态查看。只读快照，不写观看历史，这页也不能停转码。

## 1. 页面

设置子项「播放状态」，路由 `/settings/streams`。内容区单列，版式对齐观影偏好页。挂载后每 5 秒拉一次，离开页面停止。

每张卡片一个还在内存里的文件：

| 区域 | 内容 |
| --- | --- |
| 标题 | 文件名，`path.Base(相对路径)`，比下面的字段明显一号 |
| 位置 | `collection：` 集合名、`path：` 相对路径，各一行 |
| 观众 | 一个 `clientId` 一行：用户名、`视频画质 / 音频画质`、`当前时间/总时长`。没有头像 |
| 视频转码 | `#轨号 画质`，下面一条按片长比例的进度条。绿色是已缓存分片，琥珀色是正在转的窗口。有进度的观众用用户名标在对应位置 |
| 音频转码 | 与视频相同 |
| 图例 | 已缓存、正在转 |

卡片版式如下，片名和进度是示例。

![播放状态卡片](../images/playback-streams.png)

同一用户两个标签页是两行，用户名相同，进度条上各标一次。还没拉到分片时保留观众行和已有画质，不显示时间，进度条上不标名字。没有观众时写「没有正在观看的人」。没有转码轨时写「无」。没有任何播放时写「当前没有正在播放的文件」。

## 2. 接口

`GET /api/settings/streams`，挂在 `protected`。登录用户都能看全站，没有单独的管理员角色。

`PlaybackService.ListRunningStreams` 返回 `[]PlaybackStreamStatusResult`。handler 再按本批 `userId` 查一次用户名填进去。查不到时用十进制 id。

```go
type PlaybackStreamStatusResult struct {
	Name       string
	Collection string
	Path       string
	Duration   float64
	Videos     []PlaybackTranscodeStatusResult
	Audios     []PlaybackTranscodeStatusResult
	Viewers    []PlaybackViewerStatusResult
}
```

`PlaybackTranscodeStatusResult`：`Index`、`Quality`、`Heads []PlaybackHeadRangeResult`。

`PlaybackHeadRangeResult`：`Start`、`End`（秒）、`StartHead`、`EndHead`、`IsRunning`。

`PlaybackViewerStatusResult`：`ClientID`（只做列表 key，页面不展示）、`UserID`（`json:"-"`）、`Username`、`Progress`（秒，没有分片时为 null）、`Video`、`Audio`。后两者是 `*PlaybackViewerTrackResult`：`Index`、`Quality`、`Head`。

标题、集合、相对路径取 `FileStream.Info`。音视频都没有、也没有观众的 `FileStream` 不返回。按集合名、相对路径排序。观众按用户名、`clientId` 排序。轨按 index、画质排序。

当前时间取视频分片对应的关键帧秒数；没有视频分片时用音频分片。不读 `video_view_history`。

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

- tracker：同文件后续上报 `userID` 为 0 时保留原用户；快照能返回当前观众。
- 列表：文件名、集合、相对路径、观众画质和进度秒数、正在转与已缓存两段区间。
- `routes_test.go`：未登录 401；登录后能返回上述字段。

不做海报、播放按钮、从头像、停转码，也不把观看历史的进度画到条上。
