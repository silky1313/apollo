# Agent 服务端架构

## 目录边界

- `config`：集中定义、加载和校验全部运行配置。
- `server`：启动、依赖组装和 Express app 装配。
- `handler`：HTTP 路由、参数校验、错误、i18n 和 SSE。
- `service`：鉴权及其远程验证、聊天、Agent 用例编排和轮次锁。
- `dao`：仅 MySQL 数据访问。
- `client`：AI Provider 和主 Server API。
- `store`：JSONL 会话文件。

`server` 是组合根，负责创建并注入具体实现。Service 不创建连接或具体基础设施。

## 行为约束

- 保持 `/api/agent/chats`、Cookie 鉴权、错误和 SSE 格式不变。
- 同会话并发返回 409；删除顺序为 MySQL 后 JSONL。
- 断流不保存半条 assistant；成功结束后更新 chat 时间。
- 启动入口为 `dist/server/server.js`。

## 验证

- `npm run build`
- `npm test`
- `git diff --check`
- Agent Docker 镜像构建
