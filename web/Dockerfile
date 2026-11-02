FROM node:22-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
COPY agent/package.json ./agent/package.json
COPY agent/packages/agent/package.json ./agent/packages/agent/package.json
COPY agent/packages/server/package.json ./agent/packages/server/package.json
COPY agent/packages/telemetry/package.json ./agent/packages/telemetry/package.json
COPY library/node/packages/chat-protocol/package.json ./library/node/packages/chat-protocol/package.json
COPY web/package.json ./web/package.json
RUN npm ci --workspace=apollo-web --include-workspace-root
COPY agent/tsconfig.base.json ./agent/tsconfig.base.json
COPY agent/packages/agent ./agent/packages/agent
COPY library/node/packages/chat-protocol ./library/node/packages/chat-protocol
COPY web ./web
RUN npm run build --workspace=@apollo/agent \
    && npm run build --workspace=@apollo/chat-protocol \
    && npm run build --workspace=apollo-web

FROM nginx:1.27-alpine
RUN rm /etc/nginx/conf.d/default.conf
COPY infra/nginx/nginx.conf.template /etc/nginx/templates/default.conf.template
COPY --from=build /app/web/dist /usr/share/nginx/html
EXPOSE 80
