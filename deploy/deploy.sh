#!/usr/bin/env sh
# Обновляет сервисы до указанной версии образов: ./deploy.sh v0.1.0
# Запускается из GitHub Actions по SSH, но можно и руками, например для отката.
set -eu
cd "$(dirname "$0")"

tag="${1:?usage: ./deploy.sh <tag>}"

if [ ! -f .env ]; then
  echo "нет .env: скопируйте .env.example в .env и заполните" >&2
  exit 1
fi

# Запоминаем версию в .env, чтобы ручной docker compose up поднимал её же.
if grep -q '^IMAGE_TAG=' .env; then
  sed -i "s/^IMAGE_TAG=.*/IMAGE_TAG=${tag}/" .env
else
  echo "IMAGE_TAG=${tag}" >>.env
fi

docker compose pull --quiet
docker compose up -d --remove-orphans
# Старые версии образов занимают место на 30 GB диске.
docker image prune --force
docker compose ps
