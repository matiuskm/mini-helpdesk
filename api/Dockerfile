# syntax=docker/dockerfile:1
# Build: Go 1.27.5 (dipin). Runtime: Alpine dipin, non-root, tanpa shell login.
FROM golang:1.27.5-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# GOMAXPROCS/-p/GOGC rendah: server dev RAM 2 GB, compile Go tidak boleh membuat VM thrashing.
RUN GOMAXPROCS=1 GOGC=50 CGO_ENABLED=0 go build -p 1 -trimpath -buildvcs=false -ldflags="-s -w" -o /out/app .

FROM alpine:3.25.0
RUN apk add --no-cache ca-certificates tzdata \
 && addgroup -S -g 10001 app && adduser -S -G app -u 10001 -s /sbin/nologin app \
 && mkdir -p /app/storage && chown -R app:app /app
WORKDIR /app
COPY --from=build --chown=app:app /out/app /app/app
USER app
ENV SERVER_HOST=0.0.0.0
EXPOSE 8000
HEALTHCHECK --interval=15s --timeout=3s --start-period=20s --retries=5 \
  CMD wget -qO- http://127.0.0.1:8000/healthz >/dev/null || exit 1
ENTRYPOINT ["/app/app"]
