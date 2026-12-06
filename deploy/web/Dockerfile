# syntax=docker/dockerfile:1
# Образ фронтенда: сборка админки и интерфейса тестируемого, отдача через nginx (этап 0).
# Контекст сборки — корень репозитория; что в него попадает — Dockerfile.dockerignore.

FROM node:26-alpine AS build
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM nginxinc/nginx-unprivileged:1.31-alpine
COPY deploy/web/nginx.conf /etc/nginx/conf.d/default.conf
COPY deploy/web/fs-html.conf deploy/web/fs-security-headers.conf /etc/nginx/
# dist/: index.html тестируемого, admin/index.html админки, assets/ — общие файлы обеих страниц.
COPY --from=build /src/web/dist/ /usr/share/nginx/html/
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --retries=3 CMD wget -q -O /dev/null http://127.0.0.1:8080/ || exit 1
