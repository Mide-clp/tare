# Tare: one Go binary, the replay sets, and (when built) the web.
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY platform/go.mod platform/go.sum platform/
COPY core/go.mod core/go.sum core/
RUN cd core && go mod download
COPY platform/ platform/
COPY core/ core/
RUN cd core && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/tare ./cmd/tare

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=build /out/tare /usr/local/bin/tare
COPY fixtures/ /app/fixtures/
# Runs as root inside the container so it can read key files and write
# DATA_DIR bind mounts whatever their owner on the host is.
ENV TARE_FIXTURES=/app/fixtures TARE_DATA=/data TARE_WEB_DIR=/app/web TARE_ADDR=:8801
EXPOSE 8801
HEALTHCHECK --interval=10s --timeout=3s --start-period=20s CMD wget -qO- http://127.0.0.1:8801/healthz >/dev/null || exit 1
ENTRYPOINT ["tare"]
CMD ["serve"]
