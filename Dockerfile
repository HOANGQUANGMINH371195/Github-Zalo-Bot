FROM node:22-bookworm-slim AS node-deps
WORKDIR /src/bridge
COPY bridge/package.json bridge/package-lock.json ./
RUN npm ci --omit=dev --ignore-scripts

FROM golang:1.23-bookworm AS go-build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/github-zalo-bot ./cmd/server

FROM node:22-bookworm-slim
ENV NODE_ENV=production PORT=10000 ZALO_BRIDGE_SCRIPT=/app/bridge/server.mjs
WORKDIR /app
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/*
COPY --from=go-build /out/github-zalo-bot /app/github-zalo-bot
COPY --from=node-deps /src/bridge/node_modules /app/bridge/node_modules
COPY bridge/server.mjs bridge/package.json /app/bridge/
USER node
EXPOSE 10000
CMD ["/app/github-zalo-bot"]
