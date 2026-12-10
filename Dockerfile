# Keep the builder on the native build platform ($BUILDPLATFORM) and cross-compile
# for TARGETOS/TARGETARCH, avoiding a full QEMU-emulated arm64 build in CI.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
ENV CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags="-s -w" -o /perapera ./cmd/perapera

FROM alpine:3.22
RUN apk add --no-cache ca-certificates wget tzdata su-exec \
    && addgroup -S -g 10001 perapera \
    && adduser -S -D -H -u 10001 -G perapera perapera \
    && mkdir -p /data \
    && chown perapera:perapera /data
COPY --from=build /perapera /usr/local/bin/perapera
COPY --chmod=755 docker/entrypoint.sh /usr/local/bin/docker-entrypoint.sh
ENV PERAPERA_HOST=0.0.0.0 PERAPERA_DB=/data/perapera.db TZ=Asia/Shanghai
EXPOSE 8080
VOLUME ["/data"]
STOPSIGNAL SIGINT
# Initialize the mounted directory, then drop privileges immediately; the app always runs as a non-root user.
ENTRYPOINT ["/usr/local/bin/docker-entrypoint.sh"]
CMD ["/usr/local/bin/perapera"]
