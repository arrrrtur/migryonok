# Деплой

Прод — один VPS с Docker. На нём работает `docker compose` из этой папки:

| Сервис | Что делает |
| --- | --- |
| `postgres` | база, порт наружу не открыт, данные в volume `pgdata` |
| `backend` | API + бот + планировщик (`ghcr.io/arrrrtur/migryonok-backend`) |
| `web` | Caddy: HTTPS от Let's Encrypt, `/api/*`, `/telegram/*`, `/healthz` → backend, остальное — статика Mini App с SPA fallback (`ghcr.io/arrrrtur/migryonok-web`) |
| `duckdns` | раз в 5 минут обновляет IP в DuckDNS |
| `backup` | раз в сутки кладёт зашифрованную копию базы в S3-хранилище; выключен, пока не настроен (`ghcr.io/arrrrtur/migryonok-backup`) |

Логи контейнеров ограничены: 3 файла по 10 MB на сервис.

## Как выходит версия

```sh
git checkout master && git pull
git tag v0.1.0
git push origin v0.1.0
```

Workflow [Release](../.github/workflows/release.yml) по тегу `v*`:

1. гоняет CI (линтеры, тесты, сборка);
2. собирает образы backend и web и кладёт в GHCR с тегами `v0.1.0` и `latest`;
3. создаёт GitHub Release, changelog собирается из Conventional Commits ([scripts/changelog.sh](../scripts/changelog.sh));
   теги вида `v1.0.0-rc.1` помечаются как pre-release;
4. по SSH копирует на сервер `docker-compose.yml`, `deploy.sh`, `.env.example` и запускает `deploy.sh v0.1.0`:
   он сначала сохраняет дамп базы в `~/migryonok/backups` и без него новую версию не запускает;
5. проверяет, что `https://<DOMAIN>/healthz` отвечает.

Версии — [SemVer](https://semver.org/lang/ru/): `fix` → patch, `feat` → minor, `!` → major
(до 1.0.0 ломающие изменения поднимают minor).

**Откат:** Actions → Release → Run workflow → указать прежний тег, например `v0.1.0`.
Или на сервере: `~/migryonok/deploy.sh v0.1.0` (если образы приватные — сначала `docker login ghcr.io`).
Миграции базы назад не откатываются, поэтому миграции пишем обратно совместимыми.

## Разовая настройка

### 1. DuckDNS

1. Войдите на https://www.duckdns.org (через GitHub или Google).
2. Добавьте поддомен, например `migryonok` → получится `migryonok.duckdns.org`.
   В поле `current ip` впишите IP сервера.
3. Скопируйте `token` сверху страницы — он пойдёт в `.env` на сервере.

### 2. Сервер (Ubuntu 24.04)

Под root:

```sh
# Docker
curl -fsSL https://get.docker.com | sh

# Пользователь для деплоя
adduser --disabled-password --gecos "" deploy
usermod -aG docker deploy
install -d -m 700 -o deploy -g deploy /home/deploy/.ssh

# Файрвол: SSH, HTTP (нужен для выпуска сертификата), HTTPS и HTTP/3
ufw allow OpenSSH
ufw allow 80/tcp
ufw allow 443/tcp
ufw allow 443/udp
ufw enable
```

На своём компьютере создайте отдельный ключ для GitHub Actions и положите публичную часть на сервер:

```sh
ssh-keygen -t ed25519 -C migryonok-deploy -f ~/.ssh/migryonok_deploy -N ""
ssh-copy-id -i ~/.ssh/migryonok_deploy.pub deploy@<IP>
ssh-keyscan -H <IP>      # вывод пойдёт в секрет SSH_KNOWN_HOSTS
```

Под пользователем `deploy` подготовьте папку и `.env`:

```sh
ssh -i ~/.ssh/migryonok_deploy deploy@<IP>
mkdir -p ~/migryonok && cd ~/migryonok
curl -fsSLo .env https://raw.githubusercontent.com/arrrrtur/migryonok/master/deploy/.env.example
chmod 600 .env
nano .env   # DUCKDNS_TOKEN, DOMAIN, BOT_TOKEN, POSTGRES_PASSWORD (openssl rand -hex 24)
```

### 3. GitHub

Settings → Secrets and variables → Actions:

| Тип | Имя | Значение |
| --- | --- | --- |
| Secret | `SSH_HOST` | IP сервера |
| Secret | `SSH_USER` | `deploy` |
| Secret | `SSH_PRIVATE_KEY` | содержимое `~/.ssh/migryonok_deploy` (приватный ключ целиком) |
| Secret | `SSH_KNOWN_HOSTS` | вывод `ssh-keyscan -H <IP>` |
| Secret | `SSH_PORT` | необязательно, если SSH не на 22 |
| Variable | `DOMAIN` | `migryonok.duckdns.org` — для проверки после деплоя |

Секреты приложения (`BOT_TOKEN`, пароль базы, токен DuckDNS) в GitHub не нужны: они только в `.env` на сервере.
Образы в GHCR приватные, сервер скачивает их с временным токеном job — PAT заводить не нужно.

### 4. Telegram

Когда первая версия задеплоена и `https://<DOMAIN>` открывается:

- @BotFather → `/mybots` → бот → Bot Settings → Menu Button → `https://migryonok.duckdns.org`.
- Остановите локальный `make backend` с прод-токеном: два процесса с одним токеном в режиме long polling
  мешают друг другу. Для разработки удобнее отдельный тестовый бот.

### Webhook вместо long polling (необязательно)

Long polling работает и на сервере. Если захочется webhook: впишите в `.env`
`BOT_WEBHOOK_URL=https://<DOMAIN>/telegram/webhook` и `BOT_WEBHOOK_SECRET=<openssl rand -hex 32>`,
перезапустите (`docker compose up -d`) и один раз зарегистрируйте адрес:

```sh
curl "https://api.telegram.org/bot<BOT_TOKEN>/setWebhook?url=https://<DOMAIN>/telegram/webhook&secret_token=<BOT_WEBHOOK_SECRET>"
```

## Полезное на сервере

```sh
cd ~/migryonok
docker compose ps
docker compose logs -f backend
docker compose exec postgres psql -U migryonok
```

## Доступ к базе

Порт Postgres опубликован только на `127.0.0.1` сервера, из интернета он закрыт.
Пароль — `POSTGRES_PASSWORD` из `~/migryonok/.env` на сервере.

**Консоль на сервере:**

```sh
cd ~/migryonok && docker compose exec postgres psql -U migryonok
```

**GoLand (Database → + → Data Source → PostgreSQL):**

- вкладка General: Host `localhost`, Port `5432`, User `migryonok`, Password — из `.env`, Database `migryonok`;
- вкладка SSH/SSL: Use SSH tunnel → новый SSH-конфиг: Host — IP сервера, Port `22`, User `deploy`,
  Authentication type `Key pair`, Private key `~/.ssh/migryonok_deploy`.

**Туннель руками** (для любого клиента — TablePlus, DBeaver, psql):

```sh
ssh -N -L 5433:127.0.0.1:5432 -i ~/.ssh/migryonok_deploy deploy@<IP>
# в другом терминале: psql "postgres://migryonok:<пароль>@localhost:5433/migryonok"
```

Это прод: правьте данные осторожно, схему — только миграциями.

## Резервные копии

**Перед каждым обновлением** `deploy.sh` сохраняет дамп в `~/migryonok/backups` (последние пять). Он спасает от
неудачной миграции, но не от потери сервера. Вернуть базу из него (записи, сделанные после дампа, пропадут):

```sh
cd ~/migryonok && docker compose stop backend
docker compose exec postgres dropdb -U migryonok --force migryonok
docker compose exec postgres createdb -U migryonok migryonok
docker compose exec -T postgres pg_restore -U migryonok -d migryonok --exit-on-error < backups/<файл>.dump
./deploy.sh <прежний тег>
```

**Каждый день вне сервера** — сервис `backup`. Настраивается один раз:

1. На своём компьютере создайте ключ: `age-keygen -o migryonok-backup.key` (пакет `age`). Файл с закрытым ключом
   храните в менеджере паролей: без него копии не расшифровать никому. На сервер идёт только строка `age1…`.
2. Создайте закрытый бакет в любом S3-совместимом хранилище, лучше не у того провайдера, где сервер, и ключ
   доступа только к этому бакету.
3. В `~/migryonok/.env` раскомментируйте `COMPOSE_PROFILES=backup`, заполните `BACKUP_*` (образец — `.env.example`)
   и выполните `docker compose up -d`. Первая копия делается сразу, дальше в `BACKUP_HOUR` по UTC.
4. Проверьте: `docker compose logs backup` — строка «копия загружена» с размером.

Копии старше `BACKUP_KEEP_DAYS` дней удаляются, но только после того, как загрузилась новая.

**Проверка восстановления** — раз в пару месяцев, на своём компьютере (нужны `docker` и `age`). Скачайте копию
из бакета и запустите:

```sh
deploy/backup/restore-check.sh migryonok-<дата>.dump.age migryonok-backup.key
```

Скрипт восстановит её во временную базу и покажет число пользователей и приступов.

## Оповещения о сбоях

**От бота.** Впишите в `~/migryonok/.env` строку `ALERT_CHAT_ID=<ваш id в Telegram>` (id покажет, например,
@userinfobot) и выполните `docker compose up -d`. Боту нужно хотя бы раз написать `/start`. Он сообщит:

- о запуске с номером версии: после обновления и после падения, когда контейнер поднялся сам;
- об ошибке на сервере или в приложении: об одной и той же не чаще раза в час, всего не больше десяти в час.

В сообщении только название сбоя. Подробности — `docker compose logs backend`: ошибки сервера с уровнем `ERROR`,
ошибки приложения со словами `client error`. Данных дневника и имени пользователя в ошибках приложения нет.

**Снаружи.** Workflow `Monitor` каждые 15 минут открывает `https://$DOMAIN/healthz` (отвечает 204, если работают и
сервис, и база) и главную страницу. Если ответа нет три раза подряд за минуту, GitHub присылает письмо о неудачном
запуске. Чтобы приходило и сообщение в Telegram, добавьте секреты репозитория `ALERT_BOT_TOKEN` (лучше отдельный бот:
токен боевого бота даёт доступ к переписке; новому тоже напишите `/start`) и `ALERT_CHAT_ID`. Расписание GitHub неточное, запуск бывает на
10–20 минут позже; через 60 дней без коммитов GitHub его выключает и предупреждает письмом.

## Переезд на другой сервер

1. Подготовьте новый сервер по шагам выше и перенесите `.env`.
2. На старом снимите дамп и остановите всё (иначе его `duckdns` вернёт домен на старый IP):
   `docker compose exec -T postgres pg_dump -U migryonok -Fc migryonok > migryonok.dump && docker compose down`.
3. На новом поднимите базу и восстановите:
   `docker compose up -d postgres && docker compose exec -T postgres pg_restore -U migryonok -d migryonok --clean --if-exists < migryonok.dump`.
4. Поменяйте `SSH_HOST` и `SSH_KNOWN_HOSTS` в GitHub и перезапустите Release с текущим тегом.
   Контейнер `duckdns` сам переключит домен на новый IP, Caddy выпустит сертификат заново.
