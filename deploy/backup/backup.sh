#!/bin/sh
# Одна копия: дамп → проверка → шифрование открытым ключом → загрузка → удаление старых.
# Любая ошибка останавливает скрипт до удаления: без новой копии старые не трогаем.
set -eu
umask 077

# rclone берёт хранилище «s3» из переменных, файл настроек не нужен.
export RCLONE_CONFIG_S3_TYPE=s3
export RCLONE_CONFIG_S3_PROVIDER=Other
export RCLONE_CONFIG_S3_ENDPOINT="$BACKUP_S3_ENDPOINT"
export RCLONE_CONFIG_S3_REGION="${BACKUP_S3_REGION:-}"
export RCLONE_CONFIG_S3_ACCESS_KEY_ID="$BACKUP_S3_ACCESS_KEY_ID"
export RCLONE_CONFIG_S3_SECRET_ACCESS_KEY="$BACKUP_S3_SECRET_ACCESS_KEY"
export RCLONE_CONFIG_S3_NO_CHECK_BUCKET=true
# BACKUP_TARGET — другое место в записи rclone, например папка при проверке скрипта.
target="${BACKUP_TARGET:-s3:$BACKUP_S3_BUCKET}"

dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT

name="migryonok-$(date -u +%Y%m%dT%H%M%SZ).dump.age"
pg_dump -Fc -f "$dir/db.dump"
pg_restore --list "$dir/db.dump" >/dev/null
age -r "$BACKUP_AGE_RECIPIENT" -o "$dir/$name" "$dir/db.dump"

rclone copyto "$dir/$name" "$target/$name"
# check сверяет размер и хеш загруженного файла с локальным.
rclone check "$dir" "$target" --one-way --include "$name"
echo "копия загружена: $name, $(wc -c <"$dir/$name") байт"

rclone delete "$target" --include 'migryonok-*.dump.age' --min-age "${BACKUP_KEEP_DAYS:-30}d"
