# Build context is the repo root (see deploy/compose.yaml), so migrations and the web app can be copied in.
#
# Default target: the API alone. --target with-web: the API and the built web page on one origin
# (plans/public-web.md); it sets WEB_DIR, so only PUBLIC_URL is left to give it.
FROM golang:1.25-alpine AS build
WORKDIR /src/gateway
COPY gateway/go.mod gateway/go.sum ./
RUN go mod download
COPY gateway/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gateway ./cmd/gateway

# Files are copied by name, so no web/.env* file reaches the build.
FROM node:26-bookworm-slim AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-fund --no-audit
COPY web/index.html web/vite.config.ts web/tsconfig.json ./
COPY web/src ./src
RUN node_modules/.bin/vite build --logLevel warn

FROM gcr.io/distroless/static-debian12:nonroot AS base
COPY --from=build /out/gateway /gateway
COPY db/migrations /migrations
ENV MIGRATIONS_DIR=/migrations HTTP_ADDR=:8080
EXPOSE 8080
ENTRYPOINT ["/gateway"]

FROM base AS with-web
COPY --from=web /src/web/dist /web
ENV WEB_DIR=/web

# Last, so a build that names no target gets the image without the page.
FROM base AS api
