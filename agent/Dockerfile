FROM node:22-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
COPY agent/package.json ./agent/package.json
COPY agent/packages/agent/package.json ./agent/packages/agent/package.json
COPY agent/packages/server/package.json ./agent/packages/server/package.json
COPY agent/packages/telemetry/package.json ./agent/packages/telemetry/package.json
COPY library/node/packages/chat-protocol/package.json ./library/node/packages/chat-protocol/package.json
COPY web/package.json ./web/package.json
RUN npm ci
COPY agent ./agent
COPY library/node/packages/chat-protocol ./library/node/packages/chat-protocol
RUN npm run build:agent

FROM node:22-alpine
WORKDIR /app
COPY package.json package-lock.json ./
COPY agent/package.json ./agent/package.json
COPY agent/packages/agent/package.json ./agent/packages/agent/package.json
COPY agent/packages/server/package.json ./agent/packages/server/package.json
COPY agent/packages/telemetry/package.json ./agent/packages/telemetry/package.json
COPY library/node/packages/chat-protocol/package.json ./library/node/packages/chat-protocol/package.json
COPY web/package.json ./web/package.json
RUN npm ci --omit=dev --workspace=@apollo/server --include-workspace-root
COPY --from=build /app/agent/packages/agent/dist ./agent/packages/agent/dist
COPY --from=build /app/agent/packages/server/dist ./agent/packages/server/dist
COPY --from=build /app/library/node/packages/chat-protocol/dist ./library/node/packages/chat-protocol/dist
COPY locales ./locales
EXPOSE 3001
CMD ["npm", "run", "start", "--workspace=@apollo/server"]
