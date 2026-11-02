FROM node:22-alpine
WORKDIR /app
COPY package.json package-lock.json ./
COPY --parents **/package.json ./
RUN npm ci --omit=dev --workspace=@apollo/server --include-workspace-root
COPY library/node/packages/agent/dist ./library/node/packages/agent/dist
COPY library/node/packages/chat-protocol/dist ./library/node/packages/chat-protocol/dist
COPY agent/packages/server/dist ./agent/packages/server/dist
COPY locales ./locales
EXPOSE 3001
CMD ["npm", "run", "start", "--workspace=@apollo/server"]
