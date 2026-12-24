# Ежедневная зашифрованная копия базы в S3-совместимое хранилище. Версия Postgres — та же, что у
# сервиса postgres: pg_dump не должен быть старше сервера.
FROM postgres:17-alpine
RUN apk add --no-cache age rclone
COPY backup.sh run.sh /usr/local/bin/
USER postgres
ENTRYPOINT ["run.sh"]
