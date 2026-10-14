# 拆分 handler

本改动单独做，不进当前 PR。

## 包

| 包 | 路径 | 路由 | 鉴权 |
|---|---|---|---|
| `handler` | `server/internal/handler` | `/api/**` | JWT |
| `agenthttp` | `server/internal/agenthttp` | `/internal/agent/**` | `AGENT_INTERNAL_TOKEN` |

`POST /api/agent/movie/chat` 留在 `handler`。两个包不互相引用。

`agenthttp` 只依赖视频目录配置、`history`、`scanner`。`main` 分别注册两套路由。`internal_agent.go` 和 `internal_agent_test.go` 移到 `agenthttp`。

## 绑定

`bindJSON`、`bindQuery`、`bindError` 移到 `server/internal/http/bind`。`internal/http` 已是目录，不建名为 `http` 的包，避免和 `net/http` 重名。

请求结构体留在各自 handler，不导出。`TestBindErrorResponse` 跟绑定走；字段校验用例留在原 handler 测试。
