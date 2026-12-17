FROM golang:1.24-bookworm AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/wepaper ./cmd/wepaper

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates curl xz-utils fonts-noto-cjk \
  && rm -rf /var/lib/apt/lists/*

# Install official Typst static binary for millisecond server-side PDF compilation
ARG TYPST_VERSION=0.13.1
RUN curl -fsSL "https://github.com/typst/typst/releases/download/v${TYPST_VERSION}/typst-x86_64-unknown-linux-musl.tar.xz" \
  | tar -xJ --strip-components=1 -C /usr/local/bin typst-x86_64-unknown-linux-musl/typst

WORKDIR /app
COPY --from=builder /out/wepaper /usr/local/bin/wepaper
ENV WEPAPER_ADDR=:8080 \
    WEPAPER_DB_DSN=/app/data/wepaper.db
VOLUME ["/app/data"]
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/wepaper"]
