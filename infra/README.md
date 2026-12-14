# Инфраструктура хоста

Один VPS (`misk.club`, Debian 13) обслуживает staging и прод. Плейбук
воспроизводит этапы 0–5 из `~/.opencode/plan/misk-club-bot-host.md`; этап 3
(Cloudflare) выключен до появления зоны.

## Установка контроллера

```sh
pipx install ansible-core
ansible-galaxy collection install -r infra/requirements.yml
```

## Секреты

Секреты лежат в `infra/group_vars/all/vault.yml` (ansible-vault, файл не в git).
Структура — в `vault.yml.example`. Пароль vault хранится в macOS Keychain:
`infra/vault-pass.sh` отдаёт его из связки ключей.

```sh
security find-generic-password -s misk-ansible-vault -w   # пароль vault
security find-generic-password -s misk-deploy-sudo -w     # sudo для deploy
```

Создание и правка:

```sh
ansible-vault create --vault-password-file infra/vault-pass.sh infra/group_vars/all/vault.yml
ansible-vault edit   --vault-password-file infra/vault-pass.sh infra/group_vars/all/vault.yml
```

## Прогон

```sh
cd infra
ansible-playbook site.yml --vault-password-file vault-pass.sh --check --diff   # проверка
ansible-playbook site.yml --vault-password-file vault-pass.sh                  # применение
```

`--check` перед каждым прогоном обязателен: плейбук меняет firewall и sshd.

## Предохранитель

Изменения firewall и sshd применяются под таймером отката на 5 минут
(`systemd-run --on-active=5min`). После применения плейбук сам проверяет новый
SSH-вход и снимает таймер; если связь потеряна, прежние правила вернутся через
5 минут.

## Что выключено

- `cloudflare_enabled` / `cloudflare_proxy_enabled` — зона ещё не в Cloudflare;
  DNS домена на Porkbun, `misk.club` смотрит на GitHub Pages.
- `misk_tls_enabled` — сертификаты Caddy невозможны без DNS; staging отдаётся
  по HTTP на IP хоста.
- `misk_prod_enabled` — нет боевого бота и клубных ID; работает только staging.
- Выгрузка копий БД в R2 — нет ключей; копии пока локальные.
