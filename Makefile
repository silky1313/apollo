.PHONY: help image-prepare up down logs-video-server logs-nginx logs-agent-server test e2e-dev

COMPOSE := docker compose --env-file .env --env-file .env.local
E2E_DEV_MEDIA_ROOT := $(CURDIR)/test/testdata/media
E2E_DEV_COMPOSE := MEDIA_ROOT="$(E2E_DEV_MEDIA_ROOT)" $(COMPOSE)

help: ## 显示命令
	@grep -E '^[a-zA-Z0-9_][a-zA-Z0-9_-]*:.*## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "}; {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}'

image-prepare: ## 编译 Web 和 Agent Server 镜像所需产物
	bash scripts/stage-images.sh

up: image-prepare ## 构建并启动，日志输出到终端
	@test -f .env.local || { echo "缺少 .env.local"; exit 1; }
	$(COMPOSE) up --build

down: ## 停止并移除容器
	$(COMPOSE) down

logs-video-server: ## 查看 Video Server 日志
	$(COMPOSE) logs -f video-server

logs-nginx: ## 查看 nginx 日志
	$(COMPOSE) logs -f nginx

logs-agent-server: ## 查看 Agent Server 日志
	$(COMPOSE) logs -f agent-server

test: ## Video Server 单元测试
	cd video-server && go vet ./... && go test -count=1 ./...

e2e-dev: image-prepare ## 清空并重建 dev 环境，导入固定数据后测试
	@test -f .env.local || { echo "缺少 .env.local"; exit 1; }
	$(E2E_DEV_COMPOSE) down -v --remove-orphans
	$(E2E_DEV_COMPOSE) up --build -d --wait
	$(E2E_DEV_COMPOSE) exec -T mysql sh -lc 'mysql --default-character-set=utf8mb4 -u"$$MYSQL_USER" -p"$$MYSQL_PASSWORD" "$$MYSQL_DATABASE"' < test/testdata/fixtures.sql
	cd test && E2E_MEDIA_DIR="$(E2E_DEV_MEDIA_ROOT)" go test -tags=dev -count=1 -v ./e2e/test
