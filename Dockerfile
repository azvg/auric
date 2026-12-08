# syntax=docker/dockerfile:1

FROM golang:1.26-bookworm AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/auric .

FROM debian:bookworm-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates \
        ffmpeg \
        git \
        imagemagick \
        procps \
        python3 \
        tzdata \
        yt-dlp \
    && rm -rf /var/lib/apt/lists/*

RUN useradd --uid 10001 --create-home --shell /usr/sbin/nologin auric \
    && mkdir -p /app /data \
    && chown -R auric:auric /app /data

WORKDIR /app
COPY --from=builder /out/auric /app/auric
COPY --from=builder /src/.env.example /app/.env.example

USER auric

ENV DATABASE_URL=/data/database.db

VOLUME ["/data"]

ENTRYPOINT ["/app/auric"]

HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
    CMD pgrep -x auric || exit 1
