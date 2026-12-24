# Образ web: Caddy с собранной статикой Mini App и Caddyfile.
# Сборка из корня репозитория: docker build -f deploy/web.Dockerfile .
FROM node:22-alpine AS build
WORKDIR /app
COPY webapp/package.json webapp/package-lock.json ./
RUN npm ci
COPY webapp/ ./
# Версия нужна приложению, чтобы не читать сохранённые данные другой версии, и журналу ошибок.
ARG APP_VERSION=
ENV APP_VERSION=$APP_VERSION
RUN npm run build

FROM caddy:2-alpine
COPY deploy/Caddyfile /etc/caddy/Caddyfile
COPY --from=build /app/dist /srv
