#!/usr/bin/env sh
# Обновляет сервисы до указанной версии образов: ./deploy.sh v0.1.0
# Запускается из GitHub Actions по SSH, но можно и руками, например для отката.
set -eu
cd "$(dirname "$0")"

tag="${1:?usage: ./deploy.sh <tag>}"
keep=5 # сколько дампов «перед обновлением» хранить

if [ ! -f .env ]; then
  echo "нет .env: скопируйте .env.example в .env и заполните" >&2
  exit 1
fi

# Копия базы до миграций новой версии. Делаем её первой: если не вышло, .env и образы не тронуты,
# прежняя версия работает дальше. На первом деплое базы ещё нет, и копировать нечего.
# Ответ docker — в переменной: внутри [ … ] его ошибка потерялась бы, и деплой прошёл бы без копии.
running=$(docker compose ps --status running --quiet postgres)
exists=$(docker compose ps --all --quiet postgres)
if [ -n "$running" ]; then
  # В дампе медицинские данные: читать его может только владелец.
  umask 077
  mkdir -p backups
  dump="backups/$(date -u +%Y%m%dT%H%M%SZ)-before-${tag}.dump"
  trap 'rm -f "$dump.partial"' EXIT
  docker compose exec -T postgres pg_dump -U migryonok -Fc migryonok >"$dump.partial"
  # Оглавление читается — файл не пустой и не оборван.
  docker compose exec -T postgres pg_restore --list <"$dump.partial" >/dev/null
  mv "$dump.partial" "$dump"
  echo "копия базы: $dump ($(wc -c <"$dump") байт)"
  # Имя начинается с даты, поэтому порядок по имени — порядок по времени.
  ls -1 backups/*.dump | sort -r | tail -n "+$((keep + 1))" | while read -r old; do rm -f "$old"; done
elif [ -n "$exists" ]; then
  echo "postgres остановлен, копию базы снять нельзя: сначала docker compose up -d postgres" >&2
  exit 1
fi

# Запоминаем версию в .env, чтобы ручной docker compose up поднимал её же.
if grep -q '^IMAGE_TAG=' .env; then
  sed -i "s/^IMAGE_TAG=.*/IMAGE_TAG=${tag}/" .env
else
  echo "IMAGE_TAG=${tag}" >>.env
fi

# Секрет ссылок врачу создаём сами при первом обновлении: он не проходит через GitHub, и сервер не
# нужно настраивать руками. Готовый не меняем: по нему приложение показывает уже выданные ссылки.
if ! grep -q '^LINK_SECRET=.' .env; then
  secret=$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')
  sed -i '/^LINK_SECRET=$/d' .env
  # Последняя строка без перевода строки склеилась бы с новой.
  [ -z "$(tail -c1 .env)" ] || echo >>.env
  echo "LINK_SECRET=${secret}" >>.env
  echo "создан LINK_SECRET"
fi

docker compose pull --quiet
docker compose up -d --remove-orphans
# Старые версии образов занимают место на 30 GB диске.
docker image prune --force
docker compose ps
