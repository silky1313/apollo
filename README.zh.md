# Apollo

Apollo 是一个自托管的本地影视库，支持浏览和播放本地视频、记录观看进度，并通过 AI Agent 结合片库与观看历史推荐影片。

[English](README.md)

## 功能

- 多目录媒体库与文件名搜索
- HTTP Range 播放、断点续播和观看记录
- 字幕选择与时间轴偏移
- 用户注册、登录及数据隔离
- 基于 DeepSeek 的流式 AI 对话
- Agent 工具：搜索片库、读取观看历史；配置 TMDB 后可查询评分、演职员与简介
- 中英文界面切换
- Docker Compose 启动与 Flyway 数据库迁移

### 片库

浏览集合、进入目录，并按文件名搜索。

![片库](docs/images/readme/library-zh.png)

![目录](docs/images/readme/files-zh.png)

### 播放

点击文件直接播放，从上次进度继续，并调整字幕。

![播放](docs/images/readme/player-zh.png)

### AI 推荐

向 Agent 描述想看的片子。它可以搜索片库、读取观看历史；配置密钥后还可以查询 TMDB。

![AI 推荐](docs/images/readme/agent-zh.png)

### 设置

管理媒体目录，并查看当前播放与转码缓存。

![媒体目录](docs/images/readme/settings-zh.png)

![播放状态](docs/images/readme/streams-zh.png)

## 快速开始

### 1. 准备环境

- Docker
- Docker Compose v2
- Make（可选）

构建 Web 和 Agent Server 镜像需要 Node.js 22。本地开发 Video Server 还需要 Go 1.24。

### 2. 配置媒体目录

修改 `.env` 中的宿主机媒体根目录：

```dotenv
MEDIA_ROOT=/Users/your-name/Media
```

- 该目录会只读挂载到 video-server 容器的 `/media`。
- 服务启动后在「设置」中添加 Video Collection。
- 例如宿主机的 `Media/Movies` 对应 `/media/Movies`。

### 3. 配置密钥

在项目根目录创建 `.env.local`：

```dotenv
MYSQL_PASSWORD=<数据库密码>
MYSQL_ROOT_PASSWORD=<数据库 root 密码>
AUTH_JWT_SECRET=<随机长字符串>
AGENT_INTERNAL_TOKEN=<随机长字符串>
AI_API_KEY=<DeepSeek API Key>
TMDB_API_KEY=<TMDB API Read Access Token 或 v3 API Key>
```

- `.env.local` 已被 Git 忽略。
- 端口、模型和数据库名等非敏感配置位于 `.env`。
- `TMDB_API_KEY` 可选。未配置时 Agent 仍可搜索片库和读取观看历史。
- Compose 会用这些分项变量为 Video Server 组装 `MYSQL_DSN`。直接运行 Video Server 时需自行设置完整的 go-sql-driver DSN。

### 4. 启动

```bash
make up
```

没有 Make 时执行：

```bash
npm run image:prepare
docker compose --env-file .env --env-file .env.local up --build
```

- 打开 <http://localhost:5173>。
- 首次使用可直接注册账号。
- 登录页和「设置 → 常规设置」可以切换中英文。

停止服务：

```bash
make down
```

## 常用命令

```bash
make up            # 构建并启动全部服务
make down          # 停止服务
make logs-video-server # 查看 Video Server 日志
make logs-agent-server # 查看 Agent Server 日志
make logs-nginx    # 查看 Web 网关日志
make test          # Video Server 静态检查与单元测试
make e2e           # 重建测试环境并执行 E2E
```

- `make e2e` 会删除当前 Compose 数据卷并重建数据库。
- 真实 Agent 测试会调用模型并产生费用。
- 使用 `E2E_AGENT=0 make e2e` 可跳过真实模型调用。

## 项目结构

```text
apollo/
├── agent-server/   # Agent 对话服务与工具
├── infra/          # MySQL 迁移和 Nginx 配置
├── library/        # Agent loop 与聊天协议
├── locales/        # 中英文服务端文案
├── video-server/   # Go API、认证、媒体和观看记录
├── test/           # E2E 测试与固定数据
├── web/            # React + Vite 前端
├── docker-compose.yml
└── docker-compose.infra.yml
```

- 请求由 Nginx 统一入口转发。
- `/api/agent/*` 进入 Agent Server。
- 其余 `/api/*` 进入 Video Server。
- 两个服务共享 MySQL。
- 媒体目录仅以只读方式挂载到 Video Server。

## 开发检查

```bash
# Video Server
make test

# Node workspace（Agent Server、共享协议和 Web）
npm ci
npm run build
npm test
npm run lint
```

- Video Server 的默认配置位于 `video-server/config.yaml`。
- 环境变量可覆盖同名配置项，例如 `mysql.log_level` 对应 `MYSQL_LOG_LEVEL`。

## 媒体格式

- 视频索引：MP4、MKV、AVI、WebM、FLV、MOV
- 字幕：SRT、ASS、VTT

实际播放能力取决于浏览器支持的封装格式和编解码器。
