# syntax=docker/dockerfile:1

# --- Stage 1: build the admin SPA -------------------------------------------
# node:24 ships npm 11 (matching the committed package-lock.json) and glibc,
# which avoids alpine/musl native-binary edge cases (rolldown / lightningcss /
# tailwind-oxide). Build stage only — discarded in the final image.
FROM node:24-slim AS web
WORKDIR /src/web
# install deps first for layer caching. Use `npm install`, not `npm ci`: the
# lockfile is generated on the maintainer's machine and npm cannot record the
# Linux-only optional deps of the wasm fallback binaries (@emnapi/*), so a
# strict `npm ci` fails cross-platform. `npm install` re-resolves for this
# platform and honors the pinned versions it can satisfy.
COPY web/package.json web/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm install --no-audit --no-fund
COPY web/ ./
# vite outDir is ../internal/web/dist (see web/vite.config.ts)
RUN npm run build

# --- Stage 2: build the Go binary -------------------------------------------
FROM --platform=$BUILDPLATFORM golang:1.22-alpine AS build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
# overwrite the placeholder dist with the freshly built SPA before go:embed runs
COPY --from=web /src/internal/web/dist ./internal/web/dist
RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" \
    -o /out/guard-bridge ./cmd/server

# --- Stage 3: minimal runtime -----------------------------------------------
FROM alpine:3.20
RUN adduser -D -H -u 10001 bridge \
 && apk add --no-cache ca-certificates tzdata wget \
 && mkdir -p /data \
 && chown bridge:bridge /data \
 && chmod 0700 /data
WORKDIR /app
COPY --from=build /out/guard-bridge /app/guard-bridge
USER bridge
EXPOSE 8000
ENV LISTEN_ADDR=:8000 \
    UPSTREAM_BASE_URL=https://integrate.api.nvidia.com/v1 \
    UPSTREAM_TIMEOUT_MS=2500 \
    MAX_INFLIGHT=512 \
    QUEUE_WAIT_MS=0 \
    PROMPT_PROFILE=safety_guard_v3 \
    MODERATION_PROFILE=content_safety_35 \
    FAIL_MODE=safe \
    RECORD_MODE=all \
    RECORD_PREVIEW_RUNES=120 \
    MODERATION_SCORE_UNSAFE=1.0 \
    MODERATION_SCORE_CONTROVERSIAL=0.5 \
    MODERATION_SCORE_SAFE=0.0 \
    EVENT_STORE_PATH=/data/events.jsonl \
    EVENT_STORE_MAX_BYTES=104857600 \
    EVENT_STORE_MAX_FILES=5 \
    EVENT_RING_SIZE=5000
HEALTHCHECK --interval=10s --timeout=2s --retries=6 \
    CMD wget -qO- http://127.0.0.1:8000/healthz || exit 1
ENTRYPOINT ["/app/guard-bridge"]
