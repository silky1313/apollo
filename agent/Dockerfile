FROM node:22-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
COPY packages/agent/package.json ./packages/agent/package.json
COPY packages/server/package.json ./packages/server/package.json
COPY packages/telemetry/package.json ./packages/telemetry/package.json
RUN npm ci
COPY tsconfig.json tsconfig.base.json ./
COPY packages ./packages
RUN npm run build

FROM node:22-alpine
WORKDIR /app
COPY package.json package-lock.json ./
COPY packages/agent/package.json ./packages/agent/package.json
COPY packages/server/package.json ./packages/server/package.json
COPY packages/telemetry/package.json ./packages/telemetry/package.json
RUN npm ci --omit=dev
COPY --from=build /app/packages/agent/dist ./packages/agent/dist
COPY --from=build /app/packages/server/dist ./packages/server/dist
COPY --from=build /app/packages/telemetry/dist ./packages/telemetry/dist
EXPOSE 3001
CMD ["npm", "run", "start"]
