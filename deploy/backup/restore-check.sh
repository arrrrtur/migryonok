#!/bin/sh
# Проверяет, что копия восстанавливается: ./restore-check.sh <файл.dump.age> <закрытый ключ age>
# Запускайте на своём компьютере (нужны docker и age), не на сервере: закрытому ключу там не место.
# Восстанавливает в отдельный временный контейнер без сети, рабочую базу не трогает.
set -eu

file="${1:?usage: restore-check.sh <файл.dump.age> <закрытый ключ>}"
key="${2:?usage: restore-check.sh <файл.dump.age> <закрытый ключ>}"

dir=$(mktemp -d)
box="migryonok-restore-check-$$"
trap 'docker rm -f "$box" >/dev/null 2>&1 || true; rm -rf "$dir"' EXIT

(umask 077 && age -d -i "$key" -o "$dir/db.dump" "$file")

docker run -d --name "$box" --network none -e POSTGRES_HOST_AUTH_METHOD=trust postgres:17-alpine >/dev/null
i=0
# 127.0.0.1: во время первичной настройки Postgres слушает только сокет и ещё раз перезапустится.
until docker exec "$box" pg_isready -q -h 127.0.0.1 -U postgres; do
  i=$((i + 1))
  [ "$i" -lt 60 ] || { echo "временная база не запустилась" >&2; exit 1; }
  sleep 1
done

docker exec "$box" createdb -U postgres restore_check
docker exec -i "$box" pg_restore -U postgres -d restore_check --no-owner --no-privileges --exit-on-error <"$dir/db.dump"
docker exec "$box" psql -U postgres -d restore_check -At -c \
  "SELECT 'пользователей: ' || (SELECT count(*) FROM users) || ', приступов: ' || (SELECT count(*) FROM attacks)
          || ', последняя запись: ' || coalesce((SELECT max(started_at)::text FROM attacks), 'нет')"
