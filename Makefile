.PHONY: help image-prepare up down up-wsl down-wsl logs-video-server logs-nginx logs-agent-server test e2e

COMPOSE := docker compose --env-file .env --env-file .env.local
WSL_COMPOSE_FILE := docker-compose.yml:docker-compose.infra.yml:docker-compose.observability.yml:docker-compose.observability.host.yml:docker-compose.gpu.yml
WSL_COMPOSE := COMPOSE_FILE="$(WSL_COMPOSE_FILE)" docker --context wsl compose --env-file .env.wsl.local
E2E_DEV_MEDIA_ROOT := $(CURDIR)/test/testdata/media
E2E_SCRATCH := $(CURDIR)/test/e2e/scratch
E2E_COMPOSE_FILE := docker-compose.yml:docker-compose.infra.yml:test/e2e/docker-compose.e2e.yml
E2E_DEV_COMPOSE := COMPOSE_FILE="$(E2E_COMPOSE_FILE)" MEDIA_ROOT="$(E2E_DEV_MEDIA_ROOT)" E2E_SCRATCH="$(E2E_SCRATCH)" $(COMPOSE)

help: ## 显示命令
	@grep -E '^[a-zA-Z0-9_][a-zA-Z0-9_-]*:.*## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "}; {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}'

image-prepare: ## 编译 Web 和 Agent Server 镜像所需产物
	bash scripts/stage-images.sh

up: image-prepare ## 构建并启动，日志输出到终端
	@test -f .env.local || { echo "缺少 .env.local"; exit 1; }
	$(COMPOSE) up --build

down: ## 停止并移除容器
	$(COMPOSE) down

up-wsl: image-prepare ## 本机客户端构建，在 wsl 远程引擎启动
	@test -f .env.wsl.local || { echo "缺少 .env.wsl.local"; exit 1; }
	@docker context inspect wsl >/dev/null
	$(WSL_COMPOSE) up --build -d

down-wsl: ## 停止 wsl 远程引擎上的服务
	$(WSL_COMPOSE) down

logs-video-server: ## 查看 Video Server 日志
	$(COMPOSE) logs -f video-server

logs-nginx: ## 查看 nginx 日志
	$(COMPOSE) logs -f nginx

logs-agent-server: ## 查看 Agent Server 日志
	$(COMPOSE) logs -f agent-server

test: ## Video Server 单元测试
	cd video-server && go vet ./... && go test -count=1 ./...

e2e: image-prepare ## 清空并重建本地环境，导入固定数据后跑端到端测试
	@test -f .env.local || { echo "缺少 .env.local"; exit 1; }
	rm -rf "$(E2E_SCRATCH)"
	mkdir -p "$(E2E_SCRATCH)/metadata" "$(E2E_SCRATCH)/transcode"
	$(E2E_DEV_COMPOSE) down -v --remove-orphans
	$(E2E_DEV_COMPOSE) up --build -d --wait
	$(E2E_DEV_COMPOSE) exec -T mysql sh -lc 'mysql --default-character-set=utf8mb4 -u"$$MYSQL_USER" -p"$$MYSQL_PASSWORD" "$$MYSQL_DATABASE"' < test/testdata/fixtures.sql
	cd test && E2E_MEDIA_DIR="$(E2E_DEV_MEDIA_ROOT)" go test -tags=dev -count=1 -timeout 30m -v ./e2e/test
	cd test && E2E_BASE_URL=http://127.0.0.1:8080 E2E_SCRATCH="$(E2E_SCRATCH)" E2E_METADATA_DIR="$(E2E_SCRATCH)/metadata" go test -tags=e2e -count=1 -timeout 60m -v ./e2e/playback
