# syntax=docker/dockerfile:1
# Образ бэкенда: бинарники api, migrate и eventlog (обслуживание журнала событий, FR-AC-13).
# В docker-compose migrate запускается тем же образом.

# alpine: сборка без CGO, gcc и пакеты Debian не нужны; образ сборки 75 МБ против 317 МБ у trixie (сжатые).
FROM golang:1.27.5-alpine3.25 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
ARG VERSION=dev
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/api ./cmd/api && \
    CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/migrate ./cmd/migrate && \
    CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/eventlog ./cmd/eventlog

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/api /out/migrate /out/eventlog /usr/local/bin/
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/api"]
