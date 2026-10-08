.PHONY: help up down logs-server logs-web logs-agent

COMPOSE := docker compose --env-file .env --env-file .env.local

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
