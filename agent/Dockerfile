FROM node:22-alpine AS build
WORKDIR /app
COPY agent/ .
RUN npm ci && npm run build && npm prune --omit=dev

FROM node:22-alpine
WORKDIR /app
COPY --from=build /app/package.json /app/package-lock.json ./
COPY --from=build /app/node_modules ./node_modules
COPY --from=build /app/packages ./packages
COPY locales ./locales
EXPOSE 3001
CMD ["npm", "run", "start"]
