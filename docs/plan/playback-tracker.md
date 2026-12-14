# 播放会话追踪与孤儿转码回收

对应 `docs/todo.md` 紧急且重要的第一条。参照 Kyoo `transcoder/src/tracker.go`、`transcoder.go`、`filestream.go`。

已落地，对应 todo 已勾。`go test -race -count=1` 已通过 `video-server/internal/service/playback` 和 `pkg/cmap`。真片四步联调还没做。

## 1. 要解决的问题

| 问题 | 位置 | 后果 |
| --- | --- | --- |
| `clientId` 已校验并带进所有 m3u8/分片 URL，但 service 没用 | `handler/playback_stream_handler.go` `bindPlaybackQuery`、`service/playback/hls.go` | 不知道谁在看哪条流 |
| `PlaybackService.streams` 只在元数据失败时 `Remove` | `hls.go` `getFileStream` | `FileStream` 和其下所有 `VideoStream`/`AudioStream` 常驻内存 |
| 切画质/切音轨/大幅拖动/关页面后，旧 head 继续编完整个 100 分片窗口 | `stream.go` `run` | CPU/GPU 白跑，多用户时抢占正在看的流 |
| `transcodeDir/<sha>` 从不删除，重启后也不清 | `file_stream.go` `newFileStream`、`playback.go` `NewPlaybackService` | 磁盘持续增长 |
| Web 每个视频新生成一个 `clientId` | `web/src/pages/VideoPlayer.tsx` | 同一标签页切集时，追踪器认不出是同一个人换片，旧片只能等闲置超时 |

## 2. 范围

做：

- 按 `clientId` 追踪当前文件、视频轨+画质、音轨+画质、视频/音频播放位置。
- 四种回收：切画质/音轨、拖动超过 100 个分片、换片、闲置超时。
- 无人观看超过保留期后移除 `FileStream` 并删除其转码目录。
- 启动时清空 `transcodeDir`。

不做：

- Kyoo 的 `profileId` / `sessionId`（Kyoo 用来写观看历史，Apollo 观看历史走独立接口）。
- Kyoo 的 `SnapshotClients` / `/streams` 状态接口。
- 阈值进配置文件。先用常量，确有需要再挪进 `config.PlaybackConfig`。
- 进程退出时主动杀 ffmpeg。

## 3. Kyoo 对照与落点

| Kyoo | Apollo | 说明 |
| --- | --- | --- |
| `tracker.go` | 新增 `service/playback/tracker.go` | 沿用 `ClientInfo`、`Tracker` 及回收方法的落点和主控制流；省略状态快照接口，孤儿回收的观众过滤按第 5 节修正 |
| `Transcoder.clientChan` / `tracker` / `track` | `PlaybackService` 同名字段，`track` 放 `hls.go` | |
| `NewTranscoder` 清空 `Outpath` | `NewPlaybackService` 清空 `transcodeDir`，改为返回 `error` | `server/routes.go` `newHandler` 透传错误 |
| `Transcoder.GetMaster/GetVideoIndex/...` 里的 `t.track(...)` | `hls.go` 对应方法在 `getFileStream` 成功后 `s.track(...)` | init 请求不 track，与 Kyoo `GetVideoInit` 一致 |
| `FileStream.Kill` / `Destroy` | `file_stream.go` | |
| `Stream.Kill` / `KillHead` | `stream.go` 已有 `Kill` / `killHead`，不改 | |
| 直接读 `CMap.lock` / `data` 做快照 | `pkg/cmap` 增加 `Values() []V` | 不让 playback 包碰 cmap 内部字段 |

## 4. 数据结构

```go
// tracker.go
type ClientInfo struct {
	client string
	sha    string
	path   string    // 只用于日志：collection + 相对路径
	video  *VideoKey // nil 表示本次请求没带视频信息
	audio  *AudioKey
	vhead  int32     // -1 表示本次请求没带位置
	ahead  int32
}

type Tracker struct {
	clients       map[string]ClientInfo // key: clientId
	visitDate     map[string]time.Time  // key: clientId
	lastUsage     map[string]time.Time  // key: sha
	service       *PlaybackService
	deletedStream chan string
	inactiveTime  time.Duration
	retention     time.Duration
}
```

```go
// playback.go
type PlaybackService struct {
	// ...现有字段
	clientChan chan ClientInfo // 缓冲 trackerClientChanBuffer
	tracker    *Tracker
}
```

各入口上报内容（与 Kyoo 一致）：

| 入口 | video | audio | vhead | ahead |
| --- | --- | --- | --- | --- |
| `GetMaster` | nil | nil | -1 | -1 |
| `GetVideoIndex` | `{idx, quality}` | nil | -1 | -1 |
| `GetAudioIndex` | nil | `{idx, quality}` | -1 | -1 |
| `GetVideoSegment`（非 init） | `{idx, quality}` | nil | segment | -1 |
| `GetAudioSegment`（非 init） | nil | `{idx, quality}` | -1 | segment |

## 5. 回收规则

tracker 是单 goroutine 事件循环，独占三张 map，不加锁。

收到 `ClientInfo` 时：

1. 同一 client、同一 sha：缺省字段（nil / -1）沿用旧值，再写入 `clients`、`visitDate`、`lastUsage`。
2. 同一 client、同一 sha，再比较新旧：
   - 音轨或音频画质变了 → `KillAudioIfDead(旧 audio)`：没有任何 client 还在用这个 `AudioKey` 才杀。
   - 视频轨或视频画质变了 → `KillVideoIfDead(旧 video)`。
   - `|新 vhead - 旧 vhead| > 100` → `KillOrphanedHeads(旧 video)`：该流里离观众位置都超过 20 个分片的 head 被杀。
   - 音频同理。
3. 同一 client、换了 sha → `KillStreamIfDead(旧 sha)`：没有 client 还在看这个 sha 就杀掉整个 `FileStream` 的所有 head，并在保留期后投递 `deletedStream`。

### 观众位置必须按 sha 和 key 过滤

Kyoo 的 `KillOrphanedHeads` 快照的是**全部** client 的位置，不区分 sha、轨道或画质。距离取最小值，混入其他流的位置会导致**误保护**：A 片观众在第 500 段，B 片的旧 head 编到第 490 段，即使 B 的观众已经跳到第 800 段，A 的位置仍让距离变成 10，旧 head 不会被杀。

Apollo 在 `KillOrphanedHeads` 内收集位置，不新增通用清扫器：

- 先要求 `info.sha == sha`，不同文件的观众一律排除；`path` 只用于日志，不作为共享流的标识。
- 视频位置只来自 `info.video != nil && *info.video == *video` 的 client，比较 `VideoKey` 的完整值（视频轨序号 + 画质），收集其 `vhead`。
- 音频位置只来自 `info.audio != nil && *info.audio == *audio` 的 client，比较 `AudioKey` 的完整值（音轨序号 + 音频画质），收集其 `ahead`。
- 视频和音频各用自己的位置列表，不能混用，也不能用同文件其他画质或其他轨道的位置保护当前 head。

对目标子流的每个未删除 head，计算它到上述有效观众位置的最小绝对距离：**最小距离 > 20 才杀；等于 20 保留**。清理范围只限于目标 `sha` 下指定 key 的子流，不遍历或清理其他文件、画质或音轨。

空列表需要区分两种状态，不能把“没报位置”当成“没人看”：

- **没有匹配 sha + key 的 client**：目标子流无人使用，回收它的全部 head，不受其他流观众的位置影响。
- **有匹配 client，但位置为 -1**：已经声明使用这条流（例如只请求了 index），只是尚未上报分片位置。-1 不参加距离计算；只要存在这种匹配的未知位置观众，本次保守跳过该子流的孤儿距离回收，等待后续分片上报或闲置超时。`master` 里 key 为 nil 的 client 不算已声明使用某条子流。

### 验收示例

| 目标 head | 观众状态 | 结果 |
| --- | --- | --- |
| B 片 1080p，第 490 段 | A 片第 500 段；B 片 1080p 已跳到第 800 段 | 排除 A，距离 310，杀掉 B 的旧 head |
| B 片 1080p，第 490 段 | B 片 720p 在第 500 段；B 片 1080p 在第 800 段 | 排除 720p，距离 310，杀掉旧 head |
| B 片 1080p，第 490 段 | B 片 1080p 两个观众分别在第 500、800 段 | 最近距离 10，保留，仍有人需要 |
| B 片某子流，第 200 段 | 只有 A 片观众在第 500 段，没有匹配 B 子流的 client | 回收 B 子流 head，不处理 A 的 head |
| B 片 1080p，第 0 段 | B 片 1080p 的 client 只请求了 index，位置 -1 | 暂缓孤儿距离回收，不把启动中的观众当成离开 |

### 闲置客户端与残留转码回收

对应 Kyoo `tracker.go:133-156`，处理关闭页面、断网或长时间暂停后不再发送请求的客户端，清理其留下的无用转码进程。

每小时检查一次，先移除超过 1 小时没有请求的 client，再回收：

- 文件无人观看 → 杀掉该文件全部音视频 head。
- 文件还有人看 → 杀掉无人使用的音轨或画质的全部 head。
- 子流仍有人使用 → 按同 sha + key 的观众位置清理孤儿 head，保留其他观众需要的进程。

沿用这轮闲置回收，不新增两分钟全量距离扫描；正常提前编码的 head 不能仅因距离超过 20 分片就被杀掉。

收到 `deletedStream`：

- `DestroyStreamIfOld(sha)`：`lastUsage` 距今不足保留期就跳过；否则 `streams.GetAndRemove(sha)` 后异步 `Destroy`（杀 head + `os.RemoveAll(fs.out)`）。

阈值（`tracker.go` 常量）：

| 名称 | 值 | 来源 |
| --- | --- | --- |
| 闲置超时 / 扫描间隔 | 1h | Kyoo `inactive_time` |
| 保留期 | 4h | Kyoo `DestroyStreamIfOld` |
| 拖动判定 | 100 分片 | Kyoo |
| 孤儿 head 距离 | 20 分片 | Kyoo `killOrphanedHeads` |
| `clientChan` 缓冲 | 2048 | `trackerClientChanBuffer` |

`NewTracker` 用常量初始化 `inactiveTime`、`retention` 并启动事件循环。单测自己组装短时长的 `Tracker`，准备好后再 `start`。上报处理和闲置清扫写在 `start` 的 `select` 里，不另拆函数。`DestroyStreamIfOld` 仍是独立方法。

被杀的 `FileStream` 仍留在 `streams`，保留期内回来看时已就绪的分片直接复用，只补开新 head。

## 6. 并发约束

- `track` 非阻塞：channel 满就丢弃并打 warn。追踪只驱动后台清理，下一个请求会再报，不能让请求延迟依赖 tracker。
- 所有 `Kill` 都 `go` 出去执行，不在事件循环里拿流锁。
- `KillOrphanedHeads` 在事件循环里先按目标 sha + key 快照观众位置及是否存在未知位置，再 `go` 出去拿 `Stream.lock` 比对。不能在后台 goroutine 里遍历 `t.clients`。
- 上报在 `getFileStream` 成功后、调用子流的 index/segment 方法前发出；事件循环先更新 client，再计算回收快照。但 channel 异步消费、丢弃上报以及快照后新请求仍可能造成状态滞后，不能宣称“自己的新位置永远已被处理”或“所需 head 永远不会被杀”。
- `killHead` 跳过 `command == nil` 只覆盖进程尚未登记的阶段，不是完整的并发防误杀保证；保留 `GetSegment` 对消失 head 的重建机制，并用并发请求回归检查恢复行为。
- `FileStream.Kill` 先用 `cmap.Values()` 快照子流，释放 map 锁后再逐个 `Kill`，不阻塞并发的 `GetOrCreate`。
- `start` 顶部 `recover` 后重新 `go t.start()`，防止 tracker 一次 panic 后 channel 永远不被消费。

## 7. 相对 Kyoo 的改动

只改 Kyoo 有缺陷的地方，其余照搬。

1. **转码目录按实例隔离**：`FileStream.out` 从 `transcodeDir/<sha>` 改为 `transcodeDir/<sha>-<创建时间纳秒 base36>`。
   Kyoo 中 `GetAndRemove` 后异步 `RemoveAll`，若此时同一 sha 有新请求，新 `FileStream` 用同一目录，ffmpeg 刚写的分片会被删掉；而分片 channel 已关闭，之后一直返回不存在的路径，直到下一轮回收。隔离目录后新旧实例互不影响，`Destroy` 只删自己的目录。
2. **`lastUsage` 在 `Destroy` 后删除**：Kyoo 从不删，按 sha 无限增长。
3. **保留期定时用 `time.AfterFunc`**：替代 Kyoo 的 `go func(){ time.Sleep(4h) }`，语义相同，不常驻 goroutine。
4. **观众位置按 sha 和 key 过滤**：Kyoo 收集全部 client 的位置，跨文件、跨画质误保护僵尸 head。过滤后每条流只看自己的观众；位置 -1 不入距离列表，但保留“匹配观众位置尚未知”的标记，避免空列表导致启动误杀。沿用原有事件和闲置回收，不新增全量距离清扫。

## 8. Web 改动

`web/src/pages/VideoPlayer.tsx`：`clientId` 从「每个视频 `useMemo` 新建」改为「每个标签页一个」，首次生成后存 `sessionStorage`，复用 `newClientId()`。

- 同一标签页切集 → 后端识别为换 sha，立即回收旧片。
- 多标签页仍是不同 client，互不误杀。
- 刷新页面沿用同一 id，不会误判为新观众。

## 9. 测试

单测放 `service/playback/tracker_test.go`。不依赖真实 ffmpeg：head 的 `command` 用 `exec.Command("sleep", "60")` 启动，断言进程是否退出、`heads[i] == DeletedHead`。

| 用例 | 断言 |
| --- | --- |
| 同 client 切视频画质 | 旧 `VideoStream` 的 head 全被杀，新画质不受影响 |
| 两个 client 看同一画质，其中一个切走 | 旧画质 head 保留 |
| 同 client 切音轨 | 旧 `AudioStream` 被杀 |
| 视频位置跳 150 分片 | 远离该 sha + VideoKey 所有观众的 head 被杀，靠近新位置的保留 |
| 跨影片误保护回归 | A 片观众在 500；B 片同画质观众从 490 跳到 800；B 的 head 在 490。A 的位置不参与，B 旧 head 被杀，B 新位置 head 和 A 的 head 保留 |
| 同影片不同视频画质 | 720p 观众在 500 不保护 1080p 第 490 段的旧 head；1080p 自己的观众在 800 时旧 head 被杀 |
| 同影片不同视频轨 | 视频轨 1 的位置不保护视频轨 0 的 head，即使画质相同 |
| 音频过滤 | 音频孤儿回收按 sha + AudioKey 过滤；其他音轨、音频画质和视频位置不参与距离计算 |
| 同子流多观众 | 同 sha + key 有观众在 500，另一个跳到 800；第 490 段的 head 保留 |
| 无匹配观众 | 只有其他影片或其他 key 的观众，目标子流的 head 全部回收，其他子流不受影响 |
| 距离阈值边界 | 最近有效观众距 head 20 段时保留，21 段时回收 |
| 未知位置观众 | 同 sha + key 的 client 位置 -1 时不参与数值比较，但本次暂缓该子流孤儿距离回收；后续位置明确后按正常规则判断 |
| 同 client 换 sha | 旧 `FileStream` 的 head 全被杀，仍在 `streams` 中 |
| 闲置超时（短时长实例） | client 被移出，流被杀 |
| 保留期到达 | `streams` 中已移除，`out` 目录已删除，`lastUsage` 已清 |
| 保留期内有人回来 | `DestroyStreamIfOld` 跳过 |
| `clientChan` 已满 | `track` 立即返回不阻塞 |
| `NewPlaybackService` | `transcodeDir` 下旧内容被清空，目录本身保留 |
| `cmap.Values` | 返回快照，修改不影响原 map |

并发恢复测试放在现有播放分片测试旁：模拟等待目标分片时负责该分片的 head 被回收，确认 `GetSegment` 能重建并取得分片，而非一直等到超时。`testSegmentWaitStarted` 在决定等待已有 head 之后调用，测试借此在进入等待前杀掉该 head。断言和读取 heads 时持有流锁。

保留期用例用 `testAfterDestroy` 在事件循环里看 `lastUsage` 和 `streams`。`go test -race -count=1` 已通过 `video-server/internal/service/playback`、`video-server/pkg/cmap`。

本地联调（按 `local-env` 规则，临时启动 video-server）：

1. 播放一个需要转码的片子，切换画质，`ps` 确认旧画质 ffmpeg 退出。
2. 拖动到 100 分片以外，确认旧位置 ffmpeg 退出。
3. 同一标签页切到下一集，确认上一集 ffmpeg 全部退出。
4. 两个 client 分别播放 A、B：A 在第 500 段附近，B 从第 490 段跳到第 800 段；确认 B 旧位置的 ffmpeg 退出，A 和 B 新位置播放继续。

e2e 不新增：外部无法观测 ffmpeg 进程与 tracker 状态，加状态接口又超出范围。

## 10. 实施顺序

1–7 已完成，todo 已勾。真片联调未做。

1. `pkg/cmap` 加 `Values()`，补单测。
2. `file_stream.go`：`out` 按实例隔离；加 `Kill`、`Destroy`。
3. `tracker.go` 全部逻辑。
4. `playback.go`：`clientChan`、`tracker` 字段；`NewPlaybackService` 清目录、启动 tracker、返回 `error`；`server/routes.go`、`server/server.go` 透传错误。
5. `hls.go`：`track` 与五个入口的上报。日志路径在调用处 `path.Join(片库名, 相对路径)`。
6. `tracker_test.go`。
7. Web `clientId` 改为标签页级。
8. 本地联调。

## 11. 风险

- **ABR 来回切画质**：每次切换都会杀旧画质的 head，切回来要重开。Kyoo 同样如此，换来的是不为没人看的画质持续转码。
- **暂停超过 1 小时**：流被杀，恢复后从当前位置重开 head，首个分片会多等一次冷启动。保留期内已就绪的分片仍直接复用。
- **启动清空 `transcodeDir`**：依赖配置正确。`config.validate` 已要求非空；目录指错会删掉其中内容，与 Kyoo 行为一致。
