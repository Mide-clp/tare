# Tare: one Go binary, the replay sets, and the web.

# The web (web/, Svelte and Vite): it imports @platform/ui from platform/ui/src and builds its tokens with
# platform/design's builder from brand/brand.tokens.json, so those three come into the stage as well.
FROM node:22-alpine AS web
WORKDIR /src
COPY web/package.json web/package-lock.json web/
RUN cd web && npm ci --no-audit --no-fund
COPY platform/ui/src/ platform/ui/src/
COPY platform/design/ platform/design/
COPY brand/ brand/
COPY web/ web/
RUN cd web && npm run build

FROM golang:1.26-alpine AS build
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
COPY --from=web /src/web/build/ /app/web/
# Runs as root inside the container so it can read key files and write
# DATA_DIR bind mounts whatever their owner on the host is.
ENV TARE_FIXTURES=/app/fixtures TARE_DATA=/data TARE_WEB_DIR=/app/web TARE_ADDR=:8801
EXPOSE 8801
HEALTHCHECK --interval=10s --timeout=3s --start-period=20s CMD wget -qO- http://127.0.0.1:8801/healthz >/dev/null || exit 1
ENTRYPOINT ["tare"]
CMD ["serve"]
