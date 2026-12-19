# syntax=docker/dockerfile:1
# CyberCompass API: one Go binary with subcommands (serve, worker, scheduler, migrate, …).
# Targets:
#   development: the Go toolchain and air; the source is bind-mounted by docker-compose and rebuilt
#                on change. `cybercompass <command>` runs the current source through `go run`.
#   production:  a static binary on distroless (no shell, non-root), for Cloud Run (D89, D104).

ARG GO_VERSION=1.27

FROM golang:${GO_VERSION} AS base
WORKDIR /src
ENV GOFLAGS=-buildvcs=false

############################################
FROM base AS development
RUN go install github.com/air-verse/air@v1.67.4
COPY --chmod=755 docker/cybercompass-dev.sh /usr/local/bin/cybercompass
EXPOSE 8080
CMD ["air", "-c", ".air.toml"]

############################################
FROM base AS build
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# The release stamp (platform/buildinfo): APP_VERSION is the repository's VERSION file, GIT_SHA the
# commit; deploy.sh passes both. Without them the build still succeeds, and the preflight refuses
# to release it.
ARG APP_VERSION=dev
ARG GIT_SHA=unknown
# nodynamic: gen2brain/webp would otherwise link purego and need a dynamic loader, which distroless/static lacks.
RUN p=cybercompass/internal/platform/buildinfo && CGO_ENABLED=0 go build -tags nodynamic -trimpath \
    -ldflags "-s -w -X $p.Version=${APP_VERSION} -X $p.Commit=${GIT_SHA} -X $p.BuildTime=$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
    -o /out/cybercompass ./cmd/cybercompass

############################################
FROM gcr.io/distroless/static-debian12:nonroot AS production
COPY --from=build /out/cybercompass /usr/local/bin/cybercompass
EXPOSE 8080
USER nonroot:nonroot
# Distroless has no shell or curl: the binary checks itself.
HEALTHCHECK --interval=15s --timeout=3s --start-period=10s CMD ["cybercompass", "healthcheck", "--url=http://127.0.0.1:8080/up"]
ENTRYPOINT ["cybercompass"]
CMD ["serve"]
