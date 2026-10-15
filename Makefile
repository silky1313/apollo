.PHONY: help up down logs-server logs-web logs-agent test e2e

COMPOSE := docker compose --env-file .env --env-file .env.local

# e2e 用独立项目名、端口和全新数据库，不影响开发环境；shell 变量优先于 --env-file。
E2E_ENV := SERVER_PORT=18080 WEB_PORT=15173 AGENT_PORT=13001 MYSQL_PORT=13306 MEDIA_ROOT=$(CURDIR)/test/testdata
E2E_COMPOSE := $(E2E_ENV) docker compose -p apollo-e2e --env-file .env --env-file .env.local \
	-f docker-compose.yml -f docker-compose.infra.yml -f test/docker-compose.e2e.yml

help: ## 显示命令
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

up: ## 构建并启动，日志输出到终端
	@test -f .env.local || { echo "缺少 .env.local"; exit 1; }
	$(COMPOSE) up --build

down: ## 停止并移除容器
	$(COMPOSE) down

logs-server: ## 查看后端日志
	$(COMPOSE) logs -f server

logs-web: ## 查看前端日志
	$(COMPOSE) logs -f web

logs-agent: ## 查看 agent 日志
	$(COMPOSE) logs -f agent

test: ## 后端单元测试
	cd server && go vet ./... && go test -count=1 ./...

e2e: ## 拉起独立环境跑端到端测试，结束后清理；E2E_CHAT=1 时测真实对话
	@test -f .env.local || { echo "缺少 .env.local"; exit 1; }
	$(E2E_COMPOSE) up --build -d --wait
	(cd test && E2E_BASE_URL=http://localhost:15173 E2E_WEB_URL=http://localhost:15173 go test -count=1 -v ./...); \
		status=$$?; [ $$status -eq 0 ] || $(E2E_COMPOSE) logs web server agent | tail -50; \
		$(E2E_COMPOSE) down -v; exit $$status
