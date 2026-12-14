# Инфраструктура хоста

Один VPS (`misk.club`, Debian 13) обслуживает staging (`staging.misk.club`) и прод (`misk.club`). Конфигурацию хоста задаёт Ansible-плейбук из этого каталога. Как эксплуатировать хост — в [инструкции по эксплуатации](../docs/host-runbook.md).

## Состав плейбука

Плейбук `site.yml` применяет роли по порядку:

| Роль | Что настраивает |
|---|---|
| `00-base` | пакеты и автоматические обновления безопасности |
| `10-network` | firewall в nftables, ежедневное обновление диапазонов Cloudflare, параметры ядра |
| `20-ssh` | пользователь `deploy`, ключи администратора и CI, настройка sshd, fail2ban |
| `30-system` | swap, лимит журнала, Docker и лимит журналов контейнеров |
| `40-deploy` | compose-файл, Caddy, скрипты деплоя и файлы окружения |
| `50-backup` | резервное копирование, синхронизация staging, конфигурация rclone |
| `60-cloudflare` | DNS-записи доменов через API Cloudflare |

Несекретные настройки хоста — в `group_vars/all/main.yml`. Окружения staging и прода собраны там же: оба работают в режиме webhook.

## Состояние

- Прод включён: `misk_prod_enabled: true`.
- HTTPS обеспечивает Caddy: `misk_tls_enabled: true`.
- Порты 80 и 443 принимают соединения только с диапазонов Cloudflare: `cloudflare_proxy_enabled: true`.
- Роль `60-cloudflare` выключена: `cloudflare_enabled: false`.

## Установка контроллера

```sh
pipx install ansible-core
ansible-galaxy collection install -r infra/requirements.yml
```

## Секреты

Секреты лежат в `group_vars/all/vault.yml` (ansible-vault, файл не в git). Структура — в `vault.yml.example`. Пароль vault хранится в macOS Keychain: `vault-pass.sh` отдаёт его из связки ключей.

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

Изменения firewall и sshd применяются под таймером отката на 5 минут (`systemd-run --on-active=5min`). После применения плейбук сам проверяет SSH-вход и сайт и снимает таймер; если связь потеряна, прежние настройки вернутся через 5 минут.
