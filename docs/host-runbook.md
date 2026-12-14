# Хост misk.club: эксплуатация

**Хост:** `misk.club` (`misk`), Debian 13, 1 vCPU / 1.2 ГБ / 15 ГБ.
**Доступ:** `ssh deploy@misk.club` по ключу; root-вход запрещён.
Пароль `sudo` для `deploy` — в связке ключей macOS:
`security find-generic-password -s misk-deploy-sudo -a deploy -w`.

VPS используется как staging; прод-окружение выключено, пока нет боевого бота
и клубных ID (`misk_prod_enabled: false` в `infra/group_vars/all/main.yml`).

## Что где лежит

| Путь | Назначение |
|---|---|
| `/opt/misk/docker-compose.yml` | сервисы: `misk-staging`, `caddy` (прод — под профилем `prod`) |
| `/opt/misk/.env.staging` | окружение staging, `0600 root` |
| `/opt/misk/.env` | закреплённый тэг образа прода (`IMAGE_TAG`), появляется вместе с продом |
| `/opt/misk/deploy.sh` | деплой staging/прода, вызывается из `ci-deploy.sh` или root |
| `/opt/misk/ci-deploy.sh` | единственная команда CI-ключа (`deploy staging`, `deploy prod vX.Y.Z`) |
| `/opt/misk/backup.sh` | снимок БД (`misk backup`, `VACUUM INTO`) + ротация |
| `/etc/misk/firewall.nft` | таблица `inet misk` (nftables), только она и управляется |
| `/var/backups/misk` | локальные копии БД, `0700 65532:65532` |
| `infra/` | Ansible: воспроизводит этапы 0–6 |

## Деплой

Автоматически: push/merge в `master` → тесты → образ `:staging` в GHCR →
`ssh deploy@host "deploy staging"` → healthcheck. Тег `vX.Y.Z` собирает образ
без деплоя; прод — ручной запуск `Deploy` с входом `tag`.

Вручную на хосте:

```sh
sudo /opt/misk/deploy.sh staging
sudo /opt/misk/deploy.sh prod v1.2.3   # только когда включён прод
```

`deploy.sh prod` снимает копию БД текущим образом, поднимает новый тег и
записывает `IMAGE_TAG` в `.env` только после успешного healthcheck.

## Telegram: приём обновлений

Бот получает обновления по webhook (решение владельца; план изначально
предполагал long polling).

- `MISK_TELEGRAM_MODE=webhook` в `.env.staging` и `.env.prod`. При старте
  приложение вызывает `setWebhook` на `MISK_PUBLIC_URL/telegram/webhook`
  с `secret_token` из `MISK_WEBHOOK_SECRET` (секрет в vault, у каждого бота
  свой).
- Эндпоинт `/telegram/webhook` принимает только `POST` и проверяет заголовок
  `X-Telegram-Bot-Api-Secret-Token`; без него — 401, тело ограничено 1 МиБ.
- Пока webhook установлен, `getUpdates` отвечает 409 — long polling не
  запускается. Вернуться на polling: `MISK_TELEGRAM_MODE=polling` (при старте
  вызывается `deleteWebhook`).
- Проверка: `curl "https://api.telegram.org/bot<token>/getWebhookInfo"` —
  `url`, `pending_update_count: 0`, пустой `last_error_message`.
- Кнопка меню в чате с ботом — web app «Хаб»: у прода на
  `https://misk.club/app`, у staging на `https://staging.misk.club/app`.
  Ставится через `setChatMenuButton` (разово, в коде не зашита).

## Бэкап и восстановление

Ежедневно в 03:30 UTC systemd-таймер `misk-backup.timer` запускает
`backup.sh prod`; без `/opt/misk/.env.prod` юнит пропускается
(`ConditionPathExists`). Хранится 7 дневных и 4 недельных копии.

Проверка вручную:

```sh
sudo /opt/misk/backup.sh staging   # учебный прогон на staging
ls -la /var/backups/misk
```

Восстановление прода:

```sh
sudo docker compose -f /opt/misk/docker-compose.yml --profile prod stop misk-prod
sudo docker run --rm --entrypoint sh -v misk_prod-data:/data -v /var/backups/misk:/backup \
  caddy:2-alpine -c 'rm -f /data/misk.db-wal /data/misk.db-shm && cp /backup/misk-prod-YYYY-MM-DD.db /data/misk.db && chown 65532:65532 /data/misk.db'
sudo docker compose -f /opt/misk/docker-compose.yml --profile prod start misk-prod
```

### Синхронизация прода в staging

Каждую ночь в 04:30 UTC `misk-sync-staging.timer` заменяет базу staging
снимком прода (`sync-staging.sh`): снимок снимается через `misk backup`, прод
при этом работает, staging на время подмены файла останавливается и
поднимается обратно.

- Staging одноразовый: любые правки в его базе пропадут при следующей
  синхронизации.
- В staging попадают реальные персональные данные клуба (заявки, анкеты,
  отметки). Домен закрыт `noindex`, но не авторизацией — при расширении круга
  тестировщиков стоит закрыть staging через Cloudflare Access.
- Запустить вручную: `sudo /opt/misk/sync-staging.sh`.

## Наполнение архива встречами

Архив лежит в `deploy/archive` (`meetings.json` + `posters/`); афиши в git не
попадают, их нужно передать отдельно. Импорт идемпотентен: запись
сопоставляется по дате, повторный прогон обновляет существующие и добавляет
новые.

```sh
tar czf /tmp/misk-archive.tgz -C deploy archive
scp /tmp/misk-archive.tgz deploy@misk.club:/tmp/
```

На хосте:

```sh
sudo bash -c '
  set -eu
  rm -rf /tmp/misk-archive && mkdir -p /tmp/misk-archive
  tar xzf /tmp/misk-archive.tgz -C /tmp/misk-archive
  cd /opt/misk
  docker compose stop misk-staging
  docker run --rm --user 65532:65532 \
    -e MISK_DATA_DIR=/data \
    -v misk_staging-data:/data \
    -v /tmp/misk-archive/archive:/archive:ro \
    ghcr.io/xdefrag/misk-club-bot:staging archive import /archive
  docker compose start misk-staging
  /opt/misk/wait-healthy.sh misk-staging 90
'
```

Для прода — то же с `misk-prod`, томом `misk_prod-data` и образом из
`/opt/misk/.env`. Приложение на время импорта останавливается, чтобы не
конкурировать за файл базы.

## Firewall и SSH

Правила — только в таблице `inet misk`, перезагрузка `nft -f /etc/misk/firewall.nft`
её пересоздаёт. Docker-таблицы не трогаются; `flush ruleset` на хосте не
использовать.

Веб принимается только с диапазонов Cloudflare: наборы `cloudflare4` /
`cloudflare6` лежат отдельным файлом `/etc/misk/cloudflare-sets.nft` (его
подключает `firewall.nft`), а `misk-cloudflare-ips.timer` раз в сутки сверяет
их с `www.cloudflare.com/ips-v4|ips-v6`. Скрипт отбрасывает список без
известного префикса Cloudflare и применяет изменения одной транзакцией `nft`
под таймером отката, поэтому пустой набор не отрежет сайт.

Любое изменение правил или sshd — под предохранителем:

```sh
systemd-run --on-active=5min --unit=misk-rollback /bin/sh -c '<команда отката>'
# применить, проверить вход из НОВОЙ сессии
systemctl stop misk-rollback.timer
```

Плейбук делает это сам и проверяет новый SSH-вход после применения.

## Отложено

- Заполнение `application.notification_recipients` и
  `errors.notification_recipients` (Telegram user ID администраторов).
- Main Mini App и кнопка меню в BotFather на `https://misk.club/app`.
- **Выгрузка копий в R2** (этап 5): нужны ключи R2 и пароль rclone crypt.
- **Внешние оповещения**: uptime `https://misk.club/healthz` и пинг
  backup-таймера (healthchecks.io).
- В панели TornadoVPS проверить наличие внешнего L3/L4-фильтра.
