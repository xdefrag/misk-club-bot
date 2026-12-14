# Хост misk.club: отчёт о выполнении плана

**Дата:** 14 декабря 2026
**План:** `~/.opencode/plan/misk-club-bot-host.md`
**Хост:** `misk.club` (`misk`), Debian 13, 1 vCPU / 1.2 ГБ / 15 ГБ
**Объём:** этапы 0–6. Cloudflare, прод-окружение и выгрузка копий в R2
отложены решениями владельца (нет зоны, боевого бота и ключей R2).

## Итог по этапам

| Этап | Статус | Что проверено |
|---|---|---|
| 0 — сеть и ядро | выполнен | `nft list ruleset`: таблица `inet misk`, default-DROP только на INPUT; 80/443 снаружи не отвечают; 22 и ICMP работают; `ss -tulpn` — наружу только 22 |
| 1 — SSH и deploy | выполнен | `ssh deploy@` по ключу, `sudo` по паролю, `ssh root@` отклонён; fail2ban активен, jail `sshd` |
| 2 — стабильность | выполнен | swap 2 ГБ, `vm.swappiness=10`, journald 200 МБ, unattended-upgrades включён |
| 3 — Cloudflare | отложен | домен на NS Porkbun, `misk.club` смотрит на GitHub Pages |
| 4 — Docker и окружения | staging работает | `misk-staging` healthy, Caddy на :80 отдаёт 200, прод-сервис под профилем `prod` выключен |
| 5 — бэкап | локально работает | `backup.sh staging` создаёт снимок 0600, `integrity_check=ok`; таймер активен, юнит прода пропускается без `.env.prod` |
| 6 — Ansible | выполнен | `--check` чистый, полный прогон `ok=48 failed=0` |

После накатки всех этапов хост перезагружался: firewall, swap, sshd и fail2ban
поднялись сами.

## Правки в коде

- `cmd/misk/main.go` — `misk backup` больше не требует `MISK_ENV` и
  `TELEGRAM_BOT_TOKEN`, каталог берётся через `config.LoadDataDir()` (пункт
  плана этапа 5).
- `internal/bot/rsvp_test.go` — устранён флейк
  `TestCloseCompletionFailureKeepsNewRoundBlockedUntilRetry`: ожидание
  синхронизировано по записи об ошибке, а не по состоянию раунда. Тест гонялся
  30 раз и 5 раз под `-race`.

## CI/CD

- `.github/workflows/deploy.yml`: push в `master` → тесты → образ `:staging` →
  деплой staging; тег `v*` → образ без деплоя; `workflow_dispatch` с тэгом →
  прод. `ci.yml` оставлен только для pull request.
- CI-ключ записан в `authorized_keys` с `restrict,command="/opt/misk/ci-deploy.sh"`;
  ключ умеет только `deploy staging` и `deploy prod vX.Y.Z` (проверено: `id` →
  `denied`). sudo разрешён только на `deploy.sh`.
- Обнаружено и исправлено по ходу: нестабильный тест валил сборку образа.
- **Блокер:** пакет `ghcr.io/xdefrag/misk-club-bot` приватный, а у токена
  контроллера нет прав менять видимость. Хост получает `unauthorized` при
  `docker compose pull`. Нужно один раз переключить видимость пакета на Public
  (Package settings). После этого деплой по push проходит без ручных шагов.

Пока пакет приватный, staging поднят образом, собранным на хосте из `git
archive` того же коммита; после публикации пакета `deploy.sh` заменит его
образом из GHCR.

## Найденные дефекты

- **Ротация бэкапа** падала при отсутствии недельных копий: `pipefail`
  превращал неуспешный `ls` в провал задания. Заменено на `find`; проверено
  вручную (`backup ok`, ротация, права `0600`).
- **Флейк теста RSVP** (P3-1 из `docs/review-production-readiness.md`) валил CI
  без `-race`.

## Что осталось

1. Переключить видимость пакета GHCR на Public и перезапустить `Deploy`.
2. Cloudflare: добавить зону, перевести NS в Porkbun (текущий сайт на GitHub
   Pages продолжит работать, если записи повторить), затем
   `cloudflare_enabled: true` и после сертификата — прокси и
   `cloudflare_proxy_enabled: true`. Caddy получит TLS при
   `misk_tls_enabled: true`.
3. Прод: боевой токен бота и `CLUB_CHAT_ID`/`CLUB_CHANNEL_ID` в vault,
   `misk_prod_enabled: true`, затем заполнить
   `application.notification_recipients` и `errors.notification_recipients`.
4. R2: ключи и пароль rclone crypt в vault, включить выгрузку и пинг
   healthchecks.io в `backup.sh`.
5. Проверить в панели TornadoVPS внешний L3/L4-фильтр.
6. Учебное восстановление прода — после появления прода.

## Доступ

- `ssh deploy@misk.club` по ключу `xdefrag@very-good-computer`.
- Пароль `sudo` для `deploy` — в macOS Keychain, сервис `misk-deploy-sudo`.
- Пароль `ansible-vault` — в macOS Keychain, сервис `misk-ansible-vault`;
  `infra/vault-pass.sh` отдаёт его Ansible.
