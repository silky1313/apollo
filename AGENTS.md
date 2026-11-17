# Apollo

本地影视库。改动和测试都在本目录进行。

## 测试

本地 Compose 是开发环境，容器、数据库卷和测试账号都可以铲掉重建。环境不一致时直接按下面的命令重建。

需要 Docker Compose v2、Make、Node.js 22、Go 1.24。密钥在项目根的 `.env.local`。`.env` 里的 `COMPOSE_FILE` 会同时加载 `docker-compose.yml` 和 `docker-compose.infra.yml`。

### 本地启动

```bash
make up
```

先准备 Web 和 Agent Server 的镜像产物，再构建并在前台启动全部服务。只要后台进程时：

```bash
docker compose --env-file .env --env-file .env.local up --build -d --wait
```

页面入口是 http://localhost:5173，Video Server 是 http://localhost:8080。`make down` 只停容器，保留数据卷。

### 单元测试

```bash
make test
```

在 `video-server` 里执行 `go vet ./...` 和 `go test -count=1 ./...`，不启动 Compose。`make test` 只跑默认 build tag。

Node 工作区：

```bash
npm ci
npm test
npm run lint
```

### 端到端

```bash
make e2e
```

这条命令会：

1. 准备镜像产物；
2. 执行 `docker compose down -v --remove-orphans`，删除当前 Compose 的容器和数据库卷；
3. 把 `test/testdata/media` 挂到 video-server 的 `/media`，重建并等待服务就绪；
4. 导入 `test/testdata/fixtures.sql`；
5. 在 `test/` 里执行 `go test -tags=dev ./e2e/test`，再执行 `go test -tags=e2e ./e2e/playback`。

播放分片、播放列表、字幕和附件用例在 `test/e2e/playback`。请求打到 http://localhost:5173。固定账号是 `apollo_e2e_dev` / `password123`。跑完保留现场，下次再跑会先整库删掉。媒体目录只在这次命令里改成 `test/testdata/media`，不改 `.env`。片库用例只在设置 `E2E_LIBRARY_PATH` 时运行，并且这个目录要已经挂进 video-server。

`TestAgentRecommendation` 会调用真实模型并产生费用。跳过它：

```bash
E2E_AGENT=0 make e2e
```
