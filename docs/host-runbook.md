# Эксплуатация

## Тестовая среда

Как поднять тестовый контейнер, описано в [README](../README.md).

### Mini App в клиенте Telegram

Для проверки Mini App в Telegram нужен HTTPS-адрес, доступный из интернета.

1. Поднимите временный туннель к локальному порту `8080`:

   ```sh
   cloudflared tunnel --url http://127.0.0.1:8080
   # или: ngrok http 8080
   ```

2. Укажите полученный адрес без завершающего слеша в `MISK_PUBLIC_URL` файла `deploy/.env` и пересоберите контейнер:

   ```sh
   docker compose -f deploy/docker-compose.test.yml up -d --build
   ```

3. В `@BotFather` для тестового бота выполните `/setmenubutton`, укажите адрес `https://<адрес>/app` и текст кнопки, например «Афиша».
4. Там же включите Main Mini App: `Bot Settings → Configure Mini App → Enable Mini App`, адрес `https://<адрес>/app`. Без Main Mini App кнопка анкеты в клубном чате не откроет форму.
5. Откройте Mini App из меню бота и проверьте афишу, архив, карточку встречи, раздел «Моё» и кнопку «Подать заявку».
6. После проверки отключите туннель и очистите `MISK_PUBLIC_URL`.

### Резервная копия тестовой базы

```sh
docker compose -f deploy/docker-compose.test.yml exec misk /misk backup /data/backup.db
```

Восстановление:

1. Остановите контейнер:

   ```sh
   docker compose -f deploy/docker-compose.test.yml down
   ```

2. Замените файл `misk.db` в томе `misk-test-data` копией и удалите рядом файлы `misk.db-wal` и `misk.db-shm`.
3. Запустите контейнер снова и проверьте сайт.

## Хост

**Хост:** `misk.club` (`misk`), Debian 13.
**Доступ:** `ssh deploy@<адрес хоста>` по ключу. Домен для SSH не подходит: он ведёт на Cloudflare. Адрес лежит в `infra/group_vars/all/vault.yml`, поэтому разовые команды удобнее выполнять из `infra/` через `ansible misk-vps --vault-password-file vault-pass.sh -m shell -a '…'`; вход под root запрещён. Пароль `sudo` для `deploy` лежит в связке ключей macOS:

```sh
security find-generic-password -s misk-deploy-sudo -a deploy -w
```

На хосте работают staging (`staging.misk.club`) и прод (`misk.club`). Конфигурацию хоста задаёт Ansible в `infra/`. Файлы `deploy/docker-compose.prod.yml`, `deploy/.env.prod.example` и `deploy/Caddyfile.example` — локальные примеры, прод они не настраивают.

### Что где лежит

| Путь | Назначение |
|---|---|
| `/opt/misk/docker-compose.yml` | сервисы `misk-staging`, `misk-prod` и `caddy` |
| `/opt/misk/.env.staging` | окружение staging |
| `/opt/misk/.env.prod` | окружение прода |
| `/opt/misk/.env` | закреплённый тег образа прода (`IMAGE_TAG`) |
| `/opt/misk/deploy.sh` | деплой staging или прода |
| `/opt/misk/ci-deploy.sh` | единственная команда, доступная ключу CI |
| `/opt/misk/backup.sh` | снимок базы и ротация копий |
| `/opt/misk/sync-staging.sh` | замена базы staging снимком прода |
| `/opt/misk/wait-healthy.sh` | ожидание исправного состояния контейнера |
| `/etc/misk/firewall.nft` | правила nftables, таблица `inet misk` |
| `/etc/misk/cloudflare-sets.nft` | диапазоны адресов Cloudflare |
| `/var/backups/misk` | копии базы |

### Деплой

- Push в `master` запускает проверки, собирает образ с тегом `staging`, публикует его в GHCR и деплоит staging.
- Тег `vX.Y.Z` собирает образ с этим тегом и ничего не деплоит.
- Прод деплоится только вручную.

Ручной деплой прода:

```sh
gh workflow run deploy.yml --ref master -f tag=vX.Y.Z   # с компьютера
sudo /opt/misk/deploy.sh prod vX.Y.Z                    # на хосте
```

При деплое прода `deploy.sh` сначала снимает копию базы образом, который сейчас работает в проде, затем поднимает новый тег и ждёт исправного состояния 90 секунд. Если проверка не пройдена, возвращается прежний тег. Тег нового образа записывается в `/opt/misk/.env` только после успешной проверки.

### Секреты CI

Workflow деплоя использует четыре секрета GitHub Actions:

- `SSH_DEPLOY_KEY` — закрытый ключ CI, соответствующая публичная часть прописана в `misk_ci_public_key`;
- `SSH_HOST` — адрес хоста;
- `SSH_USER` — пользователь для входа по SSH (`deploy`);
- `SSH_KNOWN_HOSTS` — ключи хоста в формате `known_hosts`; оба job — `deploy-staging` и `deploy-prod` — берут его из секрета и не используют `ssh-keyscan`.

Значение `SSH_KNOWN_HOSTS` получают с доверенной машины командой `ssh-keyscan -H <host>` (только строки с ключами, без комментариев) и сверяют отпечаток с ключом на самом хосте, например `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub`. При смене ключа хоста секрет нужно обновить, иначе деплой упадёт на проверке ключа хоста.

Деплой staging вручную:

```sh
sudo /opt/misk/deploy.sh staging
```

### Приём обновлений Telegram

В окружении staging и прода задано `MISK_TELEGRAM_MODE=webhook`.

- При старте приложение регистрирует webhook на адресе `MISK_PUBLIC_URL/telegram/webhook`. Секрет берётся из `MISK_WEBHOOK_SECRET`; у каждого бота свой секрет, оба лежат в Ansible vault.
- Эндпоинт принимает только `POST`, проверяет заголовок `X-Telegram-Bot-Api-Secret-Token` и ограничивает тело 1 МиБ.
- Пока webhook зарегистрирован, `getUpdates` отвечает ошибкой 409. Чтобы вернуться к опросу сервера, установите `MISK_TELEGRAM_MODE=polling`: при старте приложение снимет webhook.
- Проверка: `curl "https://api.telegram.org/bot<token>/getWebhookInfo"` должен показать адрес, `pending_update_count: 0` и пустой `last_error_message`.

Кнопка меню в чате с ботом открывает Mini App «Хаб»: у прода `https://misk.club/app`, у staging `https://staging.misk.club/app`. Кнопка задаётся через `setChatMenuButton`, в коде она не зашита.

### Резервные копии

Таймер `misk-backup.timer` ежедневно в 03:30 UTC запускает `backup.sh prod`. Хранятся 7 дневных и 4 недельных копии. Снимок делает тот же образ, который работает в проде: образ другой версии применил бы к базе новые миграции.

Копии лежат только на хосте: `backup.sh` не отправляет их наружу.

Учебный прогон и просмотр копий:

```sh
sudo /opt/misk/backup.sh staging
ls -la /var/backups/misk
```

Восстановление прода из копии:

```sh
sudo docker compose -f /opt/misk/docker-compose.yml --profile prod stop misk-prod
sudo docker run --rm --entrypoint sh -v misk_prod-data:/data -v /var/backups/misk:/backup \
  caddy:2-alpine -c 'rm -f /data/misk.db-wal /data/misk.db-shm && cp /backup/misk-prod-YYYY-MM-DD.db /data/misk.db && chown 65532:65532 /data/misk.db'
sudo docker compose -f /opt/misk/docker-compose.yml --profile prod start misk-prod
```

### Синхронизация прода в staging

Таймер `misk-sync-staging.timer` ежедневно в 04:30 UTC запускает `sync-staging.sh`. Скрипт снимает копию базы прода через `misk backup`, не останавливая прод, затем останавливает staging, заменяет его базу этой копией и запускает staging снова.

- Staging одноразовый: любые правки в его базе пропадут при следующей синхронизации.
- Опросы посещаемости из снимка остаются за продом: staging закрывает такие раунды только в своей базе и не обращается к чату прода.
- В базе staging находятся реальные персональные данные клуба: заявки, анкеты, отметки. Домен закрыт от индексации, но не защищён паролем.

Ручной запуск:

```sh
sudo /opt/misk/sync-staging.sh
```

### Наполнение архива встречами

Архив лежит в каталоге `deploy/archive`: файл `meetings.json` и афиши в подкаталоге `posters`. Афиши в git не попадают, их передают отдельно.

Формат `meetings.json`:

```json
{
  "meetings": [
    {
      "date": "2025-07-22",
      "time": "19:00",
      "place": "Чайный Чел, Белград",
      "title": "Первое собрание института Мискатоник",
      "description": "Пьем чай, обсуждаем необсуждаемое, описываем неописуемое.",
      "topics": ["«Говард Лавкрафт и его противоречивые взгляды»"],
      "poster": "22072025.jpg"
    }
  ]
}
```

- `date` — дата встречи `ГГГГ-ММ-ДД`, `time` — время `ЧЧ:ММ`, `place` обязательно.
- `poster` — имя файла в подкаталоге `posters`. Поле можно не указывать, а флаг `--skip-posters` отключает загрузку афиш.
- Неизвестное поле и две встречи с одной датой — ошибка.

Команда импорта:

```sh
misk archive import deploy/archive
```

Импорт идемпотентен по дате встречи: повторный запуск обновляет существующую запись. Встречу с той же датой, созданную ботом, команда не перезаписывает и завершается ошибкой. Архивная встреча видна на сайте без публикации в канале.

Импорт на хосте:

1. Передайте архив на хост:

   ```sh
   tar czf /tmp/misk-archive.tgz -C deploy archive
   scp /tmp/misk-archive.tgz deploy@misk.club:/tmp/
   ```

2. На хосте остановите приложение на время импорта, чтобы два процесса не работали с базой одновременно:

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

Для прода используйте сервис `misk-prod`, том `misk_prod-data` и образ с тегом из `/opt/misk/.env`.

### Наполнение играми

Содержание игры лежит вне репозитория: локально в `deploy/games/` (каталог исключён из git и Docker), на хосте — в отдельном каталоге, который монтируется в контейнер при импорте. Команде нужен только `MISK_DATA_DIR`, токен бота не требуется.

```sh
misk games import <файл>
```

Импорт проверяет файл целиком и выполняет изменения одной транзакцией: ошибка откатывает всё. Повторный запуск обновляет уровень по `(game, slug)` и заменяет его реплики и состав ролей `left`/`right`, сохраняя попытки, очки и историю нажатий. В уровне можно задать `cast` с персонами из встроенного каталога; пропущенная роль получает `burroughs` или `mission`, а `speaker` реплики — роль `left`/`right` (старые `burroughs`/`mission` понимаются как псевдонимы). В логах и ошибках нет текстов реплик и ответов — только номер реплики.

На хосте (пример для staging):

```sh
ssh deploy@<адрес хоста> mkdir -p /tmp/misk-games
scp deploy/games/knowledge.json deploy@<адрес хоста>:/tmp/misk-games/
```

Затем на хосте:

```sh
sudo bash -c '
  set -eu
  cd /opt/misk
  docker compose stop misk-staging
  docker run --rm --user 65532:65532 \
    -e MISK_DATA_DIR=/data \
    -v misk_staging-data:/data \
    -v /tmp/misk-games:/games:ro \
    ghcr.io/xdefrag/misk-club-bot:staging games import /games/knowledge.json
  rm -r /tmp/misk-games
  docker compose start misk-staging
  /opt/misk/wait-healthy.sh misk-staging 90
'
```

Для прода используйте сервис `misk-prod`, том `misk_prod-data` и образ с тегом из `/opt/misk/.env`. База staging каждую ночь заменяется снимком прода, поэтому после синхронизации содержание игр на staging импортируют заново, пока его нет в базе прода.

### Firewall и SSH

- Правила nftables лежат только в таблице `inet misk`. Перечитать их: `nft -f /etc/misk/firewall.nft`. Команда `flush ruleset` на хосте запрещена: она удалит таблицы Docker.
- Порты 80 и 443 принимают соединения только с диапазонов Cloudflare. Диапазоны лежат в `/etc/misk/cloudflare-sets.nft`; таймер `misk-cloudflare-ips.timer` сверяет их с Cloudflare раз в сутки.
- Подключения по SSH ограничены по частоте.

Любое изменение правил firewall или sshd выполняйте под таймером отката:

```sh
systemd-run --on-active=5min --unit=misk-rollback /bin/sh -c '<команда отката>'
# применить изменение и проверить вход из НОВОЙ сессии
systemctl stop misk-rollback.timer
```

Ansible-плейбук ставит такой таймер сам и проверяет вход по SSH после применения.
