# syntax=docker/dockerfile:1
FROM node:26-alpine AS frontend-base
WORKDIR /src/frontend
COPY frontend/package*.json ./
RUN npm ci
COPY frontend/ ./

FROM frontend-base AS frontend-test
RUN npm test
FROM frontend-test AS frontend-build
RUN npm run build

FROM frontend-base AS browser-test-runner
RUN apk add --no-cache chromium
ENV PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH=/usr/bin/chromium
CMD ["npm", "run", "test:browser"]

FROM golang:1.27.4-alpine AS backend-base
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
COPY --from=frontend-build /src/backend/web/dist ./web/dist

FROM backend-base AS backend-test
RUN go vet ./... && go test ./...
FROM backend-base AS backend-race-test
RUN apk add --no-cache gcc musl-dev && go test -race ./...
FROM backend-test AS backend-build
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.appBuildTime=$(date -u +%Y-%m-%dT%H:%M:%SZ)" -o /out/home ./cmd/home

FROM alpine:3.25 AS runtime
RUN apk add --no-cache ca-certificates tzdata setpriv && \
    addgroup -g 10001 -S app && adduser -u 10001 -S -G app app && \
    mkdir -p /data/uploads && chown -R app:app /data
WORKDIR /app
COPY --from=backend-build /out/home /app/home
COPY backend/swagger-docs/ /app/swagger-docs/
COPY LICENSE /app/LICENSE
COPY --chmod=755 docker-entrypoint.sh /app/docker-entrypoint.sh
ENV HTTP_BIND_ADDR=0.0.0.0:3000 \
    SQLITE_PATH=/data/home.db \
    STORAGE_UPLOAD_DIR=/data/uploads
EXPOSE 3000
# Probes the public /api/health route on whatever port HTTP_BIND_ADDR names.
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD wget -q -O /dev/null "http://127.0.0.1:${HTTP_BIND_ADDR##*:}/api/health" || exit 1
# The entrypoint starts as root only to read the Docker socket's group, then
# drops to the app user (10001) before home starts.
ENTRYPOINT ["/app/docker-entrypoint.sh"]
