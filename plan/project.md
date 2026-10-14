# Apollo - 个人电影库

## 定位

极简的个人电影中心。扫描本地文件夹，列出电影，点击即播。附带 AI 推荐。

**设计原则：保持 Simple。文件列表就是 UI，不做元信息提取、不做封面。电影不入库，所有用户共享同一套片库；数据库只存用户和每个人自己的记录。**

## 核心功能

### 1. 电影播放

- 配置多个电影文件夹，每个文件夹 = 一个分类
- 以文件列表形式展示（文件名 + 大小 + 修改时间），类似制品 Generic 展示
- 点击文件直接播放，支持 mp4/mkv/avi/webm/flv/mov
- 支持字幕：
  - 自动加载同目录下同名字幕文件（.srt/.ass/.vtt），支持内嵌字幕提取
  - 手动加载：点击「添加字幕」按钮，弹出视频所在目录的文件列表，可选择任意字幕文件
  - 字幕时间轴微调：支持前进/后退调整偏移量（±0.5s 步进），解决音画不同步
- 支持进入子目录浏览
- 记住每个用户每部影片上次播到的位置，下次打开自动续播；看完的从片头开始

### 2. AI 推荐 Agent

对话式电影推荐：读取电影库文件列表和当前用户的观影记录，结合用户偏好推荐。

模型配置在 agent 服务。Go 只把片库和观影记录交给它，对话由 agent 完成。

## 技术方案

| 层 | 选型 | 理由 |
|----|------|------|
| 前端 | React + TypeScript + TailwindCSS | 组件化、类型安全 |
| 后端 | Go (Gin) | 高性能文件服务、单二进制部署 |
| 视频播放 | video.js + hls.js | 支持 mp4/mkv/avi/webm/flv/mov，服务端对非 mp4 格式做实时转码 |
| 转码 | FFmpeg（服务端） | 将浏览器不支持的格式实时转为可播放流 |
| AI | 独立 TypeScript agent | 模型调用放在 agent，Go 只转发对话；之后可换成 pi |
| 数据库 | MySQL 8.4 | 用户账号和播放记录；编排在 `docker-compose.infra.yml` |
| 登录 | JWT（HttpOnly Cookie） | 视频流请求也能带上登录态，有效期由 `AUTH_JWT_TTL` 配置 |
| 配置 | viper（YAML + .env） | 结构写在 YAML，取值从环境变量注入 |
| 部署 | Docker Compose | `make up` 启动，日志直接打到终端 |

## 配置

`server/config.yaml` 只保留结构，具体值用 `${VAR}` 占位（`-conf` 可指定路径）。后端先展开 `${VAR}`，未设置的变量为空串，再交给 viper 解码。逗号分隔的字符串可直接填进列表字段。

`.env` 提交到仓库，不放密钥；`.env.local` 不提交，写入完整密钥，并覆盖 `.env` 里的同名项。

电影目录用 `VIDEO_FOLDERS` 配置，每项为 `名称:路径`，省略名称时取目录名，多项用逗号分隔，例如 `电影:/data/movies/电影,纪录片:/data/movies/纪录片`。目录都要放在 `MEDIA_ROOT` 下面，Compose 会把这个目录只读挂进后端。

```bash
# .env.local 中填写 AI_API_KEY、AUTH_JWT_SECRET，以及本机电影目录。AI_API_KEY 只给 agent 用
make up            # 构建并启动，日志在当前终端
make down          # 停止
make logs-server   # 跟踪后端日志
make logs-web      # 跟踪前端日志
make test          # 后端单元测试
make e2e           # 独立环境（apollo-e2e，端口 18080/15173）跑端到端测试，结束自动清理；E2E_CHAT=1 时测真实对话
```

## 项目结构

```
apollo/
├── docker-compose.yml
├── docker-compose.infra.yml     # MySQL，经 .env 的 COMPOSE_FILE 一起启动
├── .env                         # 可提交，不含密钥
├── .env.local                   # 不提交，含完整密钥
├── Makefile                     # up / down / logs-* / test / e2e
├── infra/
│   └── mysql/sqls/              # goose 迁移 SQL，命名 YYYYMMDDNN_xxx.sql，Compose 只读挂进 server
├── agent/                       # TypeScript，电影推荐对话，server 通过 AGENT_URL 调用
├── server/
│   ├── Dockerfile
│   ├── config.yaml              # 默认值，环境变量覆盖
│   └── internal/
├── test/                        # e2e，独立 Go module，黑盒 HTTP
│   ├── docker-compose.e2e.yml
│   └── testdata/movie/          # e2e 用的视频和字幕
└── web/
    ├── Dockerfile
    └── nginx.conf.template      # 反代 /api
```

## API 设计

除注册、登录、退出外，接口都要求登录，未登录返回 401。

```
POST   /api/auth/register              # 注册并登录
POST   /api/auth/login                 # 登录，写入 apollo_token Cookie
POST   /api/auth/logout                # 退出，清除 Cookie
GET    /api/auth/me                    # 当前用户
GET    /api/config                     # 获取文件夹配置
GET    /api/videos?path=...            # path 为空返回分类列表，非空则返回该路径下文件列表
GET    /api/videos/stream?path=...     # 视频流
GET    /api/videos/subtitle?path=...   # 字幕文件
POST   /api/videos/history/open        # 记一次点开，返回续播位置 resumeSec
POST   /api/videos/history/progress    # 上报播放位置
GET    /api/videos/history?path=...    # 当前用户的播放记录，path 为空返回全部
POST   /api/agent/chats                  # 新建聊天页
GET    /api/agent/chats                  # 当前用户的聊天页，按更新时间倒序
GET    /api/agent/chats/:id              # 该页里有正文的用户/助手消息
DELETE /api/agent/chats/:id              # 删除聊天页
POST   /api/agent/chats/:id/messages     # 发送一句，响应为 SSE
```

文件列表返回结构：

```json
[
  { "name": "星际穿越.mp4", "size": 4294967296, "modified": "2025-12-01T10:00:00Z", "path": "星际穿越.mp4" },
  { "name": "子目录/", "size": 0, "modified": "2025-11-20T08:00:00Z", "path": "子目录/", "isDir": true }
]
```

## 开发计划

| 阶段 | 内容 |
|------|------|
| P0 | Go 后端：配置加载 + 文件扫描 + 流媒体服务 |
| P1 | React 前端：文件列表 + 电影播放 |
| P2 | AI Agent：独立服务上的对话式推荐，后续接入 pi |

## 亮点

1. **极简** — 文件列表就是 UI，电影不入库、无元信息提取
2. **前后端分离** — 后端 Go API 服务 + 前端 React 独立运行，各自独立开发部署
3. **多模型 AI** — OpenAI / Claude / 本地模型随意切换
