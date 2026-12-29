# Dev E2E

每次清空并重建当前 dev 环境，导入 `test/testdata` 的固定数据后执行测试。测试结束不清理，便于手动检查。

## 运行

```bash
make e2e
```

执行顺序：

1. 删除 dev 容器和数据库卷；
2. 从当前代码重建全部服务；
3. 将 `test/testdata/media` 挂载到 video-server 的 `/media`；
4. 导入包含 5 个 Video Collection 的 `test/testdata/fixtures.sql`；
5. 执行功能、播放信息和真实 Agent 测试。

## 固定数据

- 账号：`apollo_e2e_dev` / `password123`，ID 为 1
- 媒体：`test/testdata/media`，共 25 部，分为科幻电影、历史影视、美剧、诺兰精选、宫崎骏动画
- 目录：覆盖片库根目录到 5 级子目录
- 观看记录：6 部在看、6 部已看完、4 部点开未看
- 未观看候选：银翼杀手 2049、敦刻尔克、西部世界、幽灵公主等

测试结束后可访问 `http://localhost:5173` 手动检查。再次运行会先删除上一次的全部 dev 数据。

## Agent 对话测试

`TestAgentRecommendation` 调用真实模型，会产生 API 费用。测试明确要求 Agent：

1. 调用 `get_watch_history`；
2. 调用 `search_videos` 搜索银翼杀手 2049、敦刻尔克、西部世界和幽灵公主；
3. 根据工具结果给出 Markdown 推荐。

测试断言 SSE 工具生命周期、历史 API 中持久化的工具状态和 Markdown 原文，并读取 `chat_messages.payload` 确认两个 tool 都实际执行且返回非空数据。推荐文案会输出到 `go test -v` 日志并保留在对话中。

模型文案不稳定，测试不固定推荐片名，只验证工具调用、工具数据、最终回复和消息持久化。设置 `E2E_AGENT=0` 可跳过真实 Agent 测试。

`TestAgentTmdbDetails` 和 `TestAgentTmdbOutsideLibrary` 还要求配置 `TMDB_API_KEY`。前者询问具体影片的导演与评分，后者要求推荐片库外同类型影片；都只断言 TMDB 工具和 `search_videos` 被成功调用，不固定模型文案。
