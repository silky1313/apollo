#!/usr/bin/env bash
# 在宿主机编译纯 JS 产物。镜像直接从仓库复制这些产物；原生依赖仍在镜像内安装。
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"

if [ ! -d node_modules ]; then
	npm ci
fi

npm run build:agent-server
npm run build --workspace=apollo-web
