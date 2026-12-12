# Build context is the repo root (see deploy/compose.yaml), so migrations can be copied in.
FROM golang:1.25-alpine AS build
WORKDIR /src/gateway
COPY gateway/go.mod gateway/go.sum ./
RUN go mod download
COPY gateway/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gateway ./cmd/gateway

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/gateway /gateway
COPY db/migrations /migrations
ENV MIGRATIONS_DIR=/migrations HTTP_ADDR=:8080
EXPOSE 8080
ENTRYPOINT ["/gateway"]
