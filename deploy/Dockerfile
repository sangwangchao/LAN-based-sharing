# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM golang:1.23-alpine AS builder
ARG TARGETOS=linux
ARG TARGETARCH=amd64

WORKDIR /src

# Cache Go modules first
COPY backend/go.mod backend/go.sum* ./backend/
RUN cd backend && go mod download

# Copy backend source and build static binary
COPY backend ./backend
RUN cd backend && \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -o /out/lan-file-manager ./cmd/lan-file-manager

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata su-exec

COPY --from=builder /out/lan-file-manager /usr/local/bin/lan-file-manager
COPY frontend /usr/local/share/lan-file-manager/frontend
COPY deploy/entrypoint.sh /usr/local/bin/entrypoint.sh
RUN chmod +x /usr/local/bin/lan-file-manager /usr/local/bin/entrypoint.sh

ENV TZ=Asia/Shanghai \
    APP_PORT=7700 \
    FRONTEND_DIR=/usr/local/share/lan-file-manager/frontend \
    REPO_ROOT=/data/repository \
    RELEASES_DIR=/data/releases \
    CUSTOM_DIR=/data/custom \
    PUID=1026 \
    PGID=100 \
    UMASK=002

EXPOSE 7700

VOLUME ["/data/repository", "/data/releases", "/data/custom"]

ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
