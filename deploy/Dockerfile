FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o /out/guard-bridge ./cmd/server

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
    FAIL_MODE=reject \
    RECORD_MODE=all \
    RECORD_PREVIEW_RUNES=120 \
    EVENT_STORE_PATH=/data/events.jsonl \
    EVENT_STORE_MAX_BYTES=104857600 \
    EVENT_STORE_MAX_FILES=5 \
    EVENT_RING_SIZE=5000
ENTRYPOINT ["/app/guard-bridge"]
