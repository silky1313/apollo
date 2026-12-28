# 可观测性

对应 `docs/todo.md` 监控里未完成的两条。分三步：先做 Log 和 Trace，再做 Profile，Metrics 最后。

- 查询走 Grafana。Loki 查日志，Tempo 查 Trace。
- Alloy 采集。第一步上 Loki / Tempo，第二步再上 Prometheus 和 Pyroscope。
- 本地卷保留 7 天。
- 不给 Apollo 的 `agent-server` 加观测查询工具。

![Apollo 可观测性架构](../images/observability.png)

交互图见 [`observability.html`](../images/observability.html)。图是三步做完后的形态。

![指标、日志、Trace 怎么走](../images/observability-pipeline.png)

交互图见 [`observability-pipeline.html`](../images/observability-pipeline.html)。

- Alloy 是唯一采集入口。
- Trace 推到 Alloy `4317`。
- 日志由 Alloy 读 Docker stdout。
- Profile 由 Alloy 刮 pprof，写入 Pyroscope。
- 宿主机只映射 Grafana `3000` 和 Alloy `4317`。
- `/metrics` 挂在现有 HTTP 端口，第三步再加。
- `/metrics` 只给 Compose 内 Alloy 抓。

## 1. Log 与 Trace

先能按一次请求把日志和调用链捞出来。

![用 Trace ID 查一次请求](../images/observability-debug.png)

交互图见 [`observability-debug.html`](../images/observability-debug.html)。

### Trace

- 传播协议用 W3C `traceparent`。
- 没有上游 Trace 时由当前服务生成。
- nginx 透传 `traceparent`。
- nginx 把上游 `apollo-trace-id` 写入访问日志。
- `agent-server` 调 `video-server` 时带上 `traceparent`。
- 每个 HTTP 请求建 server span。
- MySQL 查询建 client span。
- 启动 ffmpeg 时建内部 span。
- ffmpeg span 挂在触发这次 head 的请求下。
- 采样率 100%。
- 响应头回 `apollo-trace-id`。
- CORS `ExposeHeaders` 加上 `apollo-trace-id`。
- 接口报错时，Web 在错误文案末尾加 `TraceId: ...`。

写入 Tempo：

- `/api/auth/*`、片库、设置、搜索、播放 info / master / index
- `/api/agent/chats*`
- `/internal/*`

只建上下文、写日志、不导出：

- HLS 分片、字幕、附件
- `/health`

- OTEL 用标准环境变量：`OTEL_SDK_DISABLED`、`OTEL_SERVICE_NAME`、`OTEL_EXPORTER_OTLP_ENDPOINT`、`OTEL_EXPORTER_OTLP_PROTOCOL=grpc`。
- 这些变量不进 `config.yaml`。
- Compose 里默认打开 SDK，endpoint 指向 `alloy:4317`。
- 本机直接跑进程时默认 `OTEL_SDK_DISABLED=true`。

### Log

- `video-server` 改用 logrus JSON。
- 有请求上下文时写 `trace_id`。
- `agent-server` 改用 JSON 打到 stdout，字段至少有 `level`、`msg`、`trace_id`。
- 访问日志继续记 method、path、status、latency。
- 访问日志补上 `trace_id`。
- 现有 playback 日志保留原来的字段，例如 `segment`、`encoderId`、ffmpeg args。
- Alloy 读 Docker stdout。
- Alloy 给每条日志打 `service_name`。
- 从 JSON 抽出 `trace_id`，做成 Loki structured metadata。
- 本机直接跑的进程日志仍看终端。

### 查询

- Grafana 用 `trace_id` 查 Loki 日志和 Tempo 调用链。
- Loki 可按 `trace_id`、`service_name`、关键字过滤。
- Tempo 按 `trace_id` 打开 span 树。

### 部署

- 观测组件写在 `docker-compose.observability.yml`。
- 第一步只起 Alloy、Loki、Tempo、Grafana。
- `.env` 的 `COMPOSE_FILE` 默认追加该文件。
- e2e 不加观测栈。
- Loki、Tempo、Pyroscope 用 filesystem。
- 配置放 `infra/observability/`。

## 2. Profile

看机器和进程此刻忙不忙、热在哪。

持续采集：

- 主机：CPU、内存、磁盘、负载。`node-exporter`。
- Linux / WSL 用 host 网络。
- Docker Desktop 看到的是 Linux VM。
- 容器：CPU、内存。`cAdvisor`。
- GPU：利用率、显存、encoder、decoder。
- GPU 用 `nvidia_gpu_exporter`，跟 `docker-compose.gpu.yml` 一起启用。
- VAAPI / QSV / VideoToolbox 这期只看主机 CPU 和内存。
- `video-server` runtime：goroutine、内存、GC。
- `agent-server` runtime：事件循环延迟、堆内存。

持续剖析：

- Pyroscope 存 profile，本地卷保留 7 天。
- Alloy 按容器 label 刮 pprof，写入 Pyroscope。
- 刮哪些由 `profiles.grafana.com/<type>.scrape: "true"` 决定。
- 刮取地址用 Compose 服务名和 `profiles.grafana.com/port`。
- `video-server` 刮 memory、cpu、goroutine、block、mutex。
- `agent-server` 刮 memory、cpu。
- `video-server` 挂 `/debug/pprof/profile`、`/debug/pprof/allocs`、`/debug/pprof/goroutine`、`/debug/pprof/block`、`/debug/pprof/mutex`。
- `agent-server` 挂 `/debug/pprof/profile`、`/debug/pprof/allocs`。
- 这两个入口只在 Compose 网络内开放。
- `/debug/pprof` 只建上下文、写日志、不导出 Trace。

查询：

- Grafana 查看主机、容器、GPU 和进程指标。
- Grafana Profiles Drilldown 查 Pyroscope 火焰图。
- 主机、容器、GPU 的持续采集走 Prometheus，这一步把 Prometheus 加进观测栈。
- 业务 `/metrics` 仍留到第三步。

## 3. Metrics

服务自己暴露业务和 HTTP 指标。

![指标从哪来](../images/observability-metrics.png)

交互图见 [`observability-metrics.html`](../images/observability-metrics.html)。

`video-server`：

- HTTP：按路由模板统计次数和延迟。
- HTTP 标签用路由模板。
- 播放：`apollo_playback_file_streams`、`apollo_playback_viewers`、`apollo_playback_transcode_heads`。
- ffmpeg：`apollo_playback_ffmpeg_duration_seconds`，标签 `kind=video|audio`、`hwaccel`。
- 播放 gauge 在抓取时从 `PlaybackService` 现读。
- 播放 gauge 与设置页状态快照同源。

`agent-server`：

- HTTP：按路由统计次数和延迟。
- 进行中的对话数：`apollo_agent_inflight_jobs`。

HTTP 延迟 histogram bucket 用 `0.02, 0.05, 0.1, 0.2, 0.5, 1, 2, 5, 10, 30, 60`。

- `/metrics`、`/health`、`/debug/pprof` 只建上下文、写日志、不导出 Trace。

查询：

- Grafana 用 PromQL 查业务和 HTTP 指标。
