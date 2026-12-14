# 长期偏好记忆

对应 `docs/todo.md`。Agent 用工具保存值得长期保留的用户观影偏好，跨对话用于个性化推荐。模型可根据有依据的上下文主动保存，不要求用户明确提出记忆请求。推荐先读记忆，再用观看历史。同主题偏好变化时更新 `content`。设置页只读展示。

## 1. 业界

少量长期偏好由模型判断并调用工具写入，推荐时整表读入（ChatGPT saved memories、Letta core memory）。不另建自动抽取流程（Mem0），不做向量检索。偏好变化更新同一行，不留旧版本。

## 2. 怎么做

三个工具，外加设置页只读接口。`agent-server` 声明工具并带上当前 `userId`，`video-server` 存 MySQL。模型不传用户 id。

| 工具 | 参数 | 行为 |
| --- | --- | --- |
| `get_memories` | 无 | 返回该用户全部记忆：`topic`、`content` |
| `save_memory` | `topic`、`content` | 同用户同 `topic` 已有则更新 `content`，否则插入 |
| `delete_memory` | `topic` | 删掉该主题。不存在也成功，返回剩余列表 |

`topic` 是模型起的稳定键，`^[a-z][a-z0-9_]{0,63}$`。同一件事只留一个 `topic`。写入或删除前先读已有记忆；已有主题能覆盖就更新它，两条说的是同一件事就删掉多余的。`content` 用一句话描述当前偏好，最长 200 字。

`moviePrompt`：

- 记忆用于跨对话保留观影偏好，让推荐更贴合用户。
- 推荐前先 `get_memories`，再 `get_watch_history`。
- 用户当前要求优先；已有记忆优先于临时从观看历史推断的口味。
- 模型认为有依据且值得长期保留时，可主动 `save_memory`，不限于用户当轮明确声明或改口。
- 可记题材、风格、节奏、片长、观影语言、配音与字幕语言、影视交流中的回复语言。
- 不要仅凭打开、看完或弃看一部片就认定喜恶。
- 不要把一次性要求存成长期偏好。
- 写入或删除前先 `get_memories`。同一件事只留一个 `topic`；重复的用 `delete_memory` 删掉。用户放弃某条偏好时也删除。

设置页 `GET /api/settings/memories`。用户 id 从登录态取，只展示 `topic` 和 `content`，不能改、不能删。

### 表

`infra/mysql/sqls/V3__user_memories.sql`：

```sql
CREATE TABLE user_memories (
  user_id    BIGINT UNSIGNED NOT NULL,
  topic      VARCHAR(64)  NOT NULL,
  content    VARCHAR(200) NOT NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (user_id, topic)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

不建外键。时间列由 MySQL 维护。

### 落点

- `dto/user_memory.go`、`dao/user_memory.go`、`service/user_memory.go`
- Agent：`GET/POST/DELETE /internal/agent/memories`，工具 `harness/tool/memories.ts`
- 设置：`GET /api/settings/memories`，`SettingsPage` 只读列表

## 3. 测试

`make e2e` 部署环境后跑。现有 `TestAgentRecommendation` 不改。

1. memory 是否可用。`dev_test.go` 打 HTTP，登录用户和 agent token 用现成的：

- `POST /internal/agent/memories` 写入 `avoid_horror` / 「不要推荐恐怖片」。设置页 `GET` 和 `GET /internal/agent/memories?userId=` 都返回这一行。
- 同一 `topic` 再 `POST`「可以看恐怖片」。两个 `GET` 都只剩新 content，`user_memories` 里该用户该 `topic` 仍是一行。
- 另一个 `userId` 的 internal `GET` 为空，设置页仍是登录用户的记忆。
- 缺 agent token、非法 `topic`、超长 `content` 返回对应错误。
- `DELETE /internal/agent/memories?userId=&topic=` 删掉该行；再删一次仍成功。设置页不再返回它。

2. 模型是否会用。`agent_test.go` 新增一条，`E2E_AGENT=0` 时跳过。用户消息不点名工具：

- 新对话说「我以后都不看恐怖片」，断言调用了 `save_memory` 且成功，设置页能看到这条记忆。
- 同一对话接着说「其实恐怖片也可以」。断言再次 `save_memory` 成功，设置页只剩新 content，该 `topic` 仍是一行。
- 再开一个新对话只说「推荐一部现在可以看的」，断言调用了 `get_memories` 和 `get_watch_history`，且 `get_memories` 的结果是更新后的那条。不断言推荐片名。
- 先写入 `avoid_horror` 和 `horror_avoidance` 两条相同偏好，再说「只留一条，删掉另一条」。断言调用了 `delete_memory`，恐怖片偏好只剩一条。

## 4. 实施

先打通存储和 HTTP，再接工具和设置页，最后跑模型用例。

1. 加 `V3__user_memories.sql`。
2. `dto`、`dao`、`service`：校验 `topic` / `content`，按 `(user_id, topic)` 插入或更新 `content`，按用户列出。
3. Handler 增加 `UserMemoryService`。`GET/POST /internal/agent/memories`，`GET /api/settings/memories`。`routes_test.go` 补路径，现有 `handler.New` 调用一起改。
4. `dev_test.go` 跑第 3 节第 1 组，确认写入、更新、隔离和错误返回。
5. `VideoServerClient` 增加读写。`get_memories`、`save_memory` 挂到 `createMovieTools`，改 `moviePrompt`。工具单测确认 `userId` 来自闭包。
6. `SettingsPage` 只读列出 `topic` 和 `content`。
7. `agent_test.go` 跑第 3 节第 2 组。打开设置页看这条记忆。
