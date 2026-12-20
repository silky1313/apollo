# 轻量 trace log

对应 `docs/todo.md` 查询 log。进程内保留最近日志，按一次请求或一次播放捞出来。对照 Kyoo `transcoder/slog.go`、`otel.go`、`main.go` 的请求日志：日志跟着 context 走。Kyoo 再导出到 OTLP；Apollo 没有 collector，不引入 OpenTelemetry、Jaeger、Loki。

## 1. 要解决的问题

| 问题 | 位置 | 后果 |
| --- | --- | --- |
| 日志只有 stdout 文本 | `server.go` `setupLogging` | 多路播放、ffmpeg、tracker、HTTP 混在一起 |
| `logrus.WithContext` 不打印 context 里的值 | playback 各处 | 调用点传了 ctx，输出里仍然对不上是哪一次请求 |
| access log 没有请求标识 | `mid/access_log.go` | 无法从一条 `request` 找回同一次调用的转码日志 |
| 分片请求远多于真正要看的日志 | `GetVideoSegment` / `GetAudioSegment` | 成功分片把任何固定长度的缓冲区冲掉 |
| ffmpeg 日志比 HTTP 请求活得久 | `stream.go` `context.WithoutCancel` | 请求结束后，后续 `running ffmpeg`、`segment got ready` 失去请求身份 |
| tracker 回收没有请求 context | `tracker.go` | `nobody is watching`、`killing orphaned head` 只能靠 `path` 字段对上文件 |

## 2. 范围

做：

- 每个 HTTP 请求一个 `traceId`，写进 request context 和响应头 `X-Trace-Id`。
- 播放请求再带上 `clientId`、集合名、相对路径。`context.WithoutCancel` 会留下这些值，ffmpeg 不用改调用方式。
- logrus hook 把符合条件的日志拷进定长 ring，并在 stdout 上补 `trace`、`client`、`path`。
- 设置页按 `traceId`、`clientId`、路径、级别查看。播放状态里每个观众可以跳到自己的日志。

不做：

- 落盘、MySQL、日志采集器、采样配置。容量用 `tracelog` 包内常量。
- agent-server。那边只有启动和退出两行 `console.log`。
- 改现有日志文案，或把 Debug 收进 ring。
- 自动刷新。日志页自己的轮询会占满 ring。
- 记录 Authorization、Cookie、JWT、agent token。

## 3. 入库

`video-server/internal/tracelog` 持有 ring，容量 2000，满了丢最旧的。hook 在 `setupLogging` 挂到 `logrus.StandardLogger()`。

一条日志入库，满足任一条件：

- context 里有 `traceId`
- 级别 ≥ Warn
- 字段里已有 `client` 或 `path`

并且没有跳过标记。跳过标记只影响 ring，stdout 仍按今天的格式打。

跳过这些 2xx，避免 ring 被刷掉：

- `GET /api/videos/playback/:video/:quality/:chunk`
- `GET /api/videos/playback/audio/:audio/:quality/:chunk`（含 `init.mp4`）
- `GET /api/settings/logs`

同一路径的 4xx/5xx 入库。`master.m3u8`、两种 `index.m3u8`、播放 info、字幕、附件的 access 入库。

GORM 走 `logrus.StandardLogger().Printf`，没有 trace，Info 不入库。Warn 及以上入库。

stdout 仍是现在的 `TextFormatter`。入库的那条额外带上 context 里的 `trace`、`client`、`path`、`collection`。单条进 ring 的字段值超过 4KB 就截断；stdout 不截断，`running ffmpeg` 的完整参数还在终端里。

播放中间件从 query 读取身份，`clientId` 必须符合现有 UUID 正则，路径最长 512 个 rune。tracker 已有的 `path` / `client` 字段直接满足入库条件，回收逻辑不动。

## 4. 查询

`GET /api/settings/logs`，挂在 `protected`。登录用户看全站，与播放状态相同。

handler 读 query、调 `tracelog.List`、转成 `[]TraceLogResult`。没有业务规则，不设 service，也不进 DAO。

```go
type TraceLogQuery struct {
	TraceID  string `form:"traceId"`
	ClientID string `form:"clientId"`
	Path     string `form:"path"`  // 子串，区分大小写
	Level    string `form:"level"` // 最低级别，空和 info 一样；warn / error
	Limit    int    `form:"limit"` // 默认 200，最大 500
}

type TraceLogResult struct {
	Time       time.Time         `json:"time"`
	Level      string            `json:"level"`
	Message    string            `json:"message"`
	TraceID    string            `json:"traceId"`
	ClientID   string            `json:"clientId"`
	Path       string            `json:"path"`
	Collection string            `json:"collection"`
	Fields     map[string]string `json:"fields,omitempty"`
}
```

`Fields` 不再重复 `trace`、`client`、`path`、`collection`。结果按时间从新到旧，没有游标。空结果返回 `[]`。

## 5. 页面

设置子项「运行日志」，路由 `/settings/logs`，放在「播放状态」下面。

筛选项：traceId、clientId、路径、最低级别。点「刷新」才请求。打开页面时如果 URL 带了 `clientId` 或 `traceId`，填进筛选项并请求一次。

每行：时间、级别、消息、traceId、clientId、路径。Error 用现有错误色，Warn 用琥珀色。没有符合条件的日志时写「没有符合条件的日志」。

播放状态的观众行右侧加「日志」，进入 `/settings/logs?clientId=`。页面上仍然不展示 clientId 原文。

## 6. 落点

| 改动 | 位置 |
| --- | --- |
| ring、context、hook、`List` | 新增 `internal/tracelog` |
| 生成 `traceId`，播放请求写入 client / 路径，设置 `X-Trace-Id` | 新增 `internal/http/mid/trace.go`，挂在 `AccessLog` 之前 |
| access 使用 request context，并给第 3 节的 2xx 打跳过标记 | `internal/http/mid/access_log.go` |
| `TraceLogQuery`、`TraceLogResult` | 新增 `internal/dto/tracelog.go` |
| `ListSettingsLogs` | `internal/handler`，路由在 `server/routes.go` |
| 菜单和页面 | `web/src/components/Sidebar.tsx`、`App.tsx`、新增日志页；`api` 与 `types` 补查询 |
| 观众行链接 | `web/src/pages/PlaybackStatusPage.tsx` |

## 7. 测试

`tracelog`：

- 超过 2000 条时丢掉最旧的。
- 按 `clientId`、路径子串、最低级别过滤，新的在前。
- context 里的 trace 会出现在 stdout 字段和 ring 里。
- `context.WithoutCancel` 之后 hook 仍读得到 `clientId`。
- 只有 `encoderId` 的 Info 不入库；带 `path` 的 Info 入库；Warn 入库。
- 字段值超过 4KB 时，ring 里截断。

`access_log`：分片 200 不入库，分片 500 入库；`/api/settings/logs` 的 200 不入库；普通接口 200 入库且带 `traceId`。

`routes_test.go`：登记 `GET /api/settings/logs`。无 JWT 为 401。
