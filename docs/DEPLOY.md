# Развёртывание spchat на Linux VPS

Схема: **nginx** (TLS, статика, WebSocket-прокси) → **spchat** на
`127.0.0.1:8080` → файл SQLite. Всё работает под отдельным пользователем.

## 1. Требования

- Linux VPS (Debian 12 / Ubuntu 22.04+ или аналогичный).
- Домен и доступ к портам 80/443.
- Go 1.25.3+ для сборки (или готовый бинарник).
- nginx, systemd, при желании certbot.
- Пакет `sqlite3` для резервных копий.

Сборка **не требует CGO**:

```bash
GOTOOLCHAIN=local CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o spchat ./cmd/spchat
```

Можно собрать локально (в том числе на Windows) и скопировать бинарник на сервер.

## 2. Пользователь и каталоги

```bash
sudo useradd --system --home-dir /var/lib/spchat --shell /usr/sbin/nologin spchat
sudo mkdir -p /opt/spchat /etc/spchat /var/lib/spchat
sudo chown -R spchat:spchat /var/lib/spchat
sudo chmod 750 /var/lib/spchat
```

- `/opt/spchat/spchat` — бинарник.
- `/etc/spchat/config.toml` — конфигурация.
- `/var/lib/spchat/spchat.db` — база.

## 3. Конфигурация

```bash
sudo cp config.example.toml /etc/spchat/config.toml
sudo chown root:spchat /etc/spchat/config.toml
sudo chmod 640 /etc/spchat/config.toml
```

Отредактируйте:

```toml
listen = "127.0.0.1:8080"
database = "/var/lib/spchat/spchat.db"
public_url = "https://chat.example.com"
owner_nick = "Владелец"

trusted_proxies = ["127.0.0.1/8", "::1/128"]

# При необходимости — почта для восстановления пароля.
smtp_addr = "smtp.example.com:587"
smtp_user = "chat@example.com"
smtp_password = "app-password"
smtp_from = "chat@example.com"
```

Важно: `public_url` должен совпадать с внешним адресом (схема + домен).
При `https://` сессионные cookie автоматически получают флаг `Secure`.
Сервер слушает только loopback; наружу его публикует nginx.

Первый администратор — ник из `owner_nick`. Зарегистрируйте его после запуска;
вход этим ником даёт уровень 1000.

## 4. Бинарник и systemd

```bash
sudo cp spchat /opt/spchat/spchat
sudo chown root:root /opt/spchat/spchat
sudo chmod 755 /opt/spchat/spchat
sudo cp deploy/spchat.service /etc/systemd/system/spchat.service
sudo systemctl daemon-reload
sudo systemctl enable --now spchat
```

Проверка:

```bash
systemctl status spchat
journalctl -u spchat -f
curl -fsS http://127.0.0.1:8080/healthz
```

Юнит запускает сервис от пользователя `spchat`, пишет только в
`/var/lib/spchat`, включает базовую изоляцию systemd. Если бинарник лежит в
другом месте, поправьте `ExecStart`.

## 5. nginx и TLS

Установите nginx и certbot, затем:

```bash
sudo cp deploy/nginx.conf.example /etc/nginx/sites-available/spchat
sudo sed -i 's/chat.example.com/ваш.домен/g' /etc/nginx/sites-available/spchat
sudo ln -s /etc/nginx/sites-available/spchat /etc/nginx/sites-enabled/spchat
sudo nginx -t
```

Для сертификата Let's Encrypt:

```bash
sudo apt install certbot python3-certbot-nginx
sudo certbot --nginx -d ваш.домен
sudo nginx -t && sudo systemctl reload nginx
```

Пример конфига уже содержит WebSocket-заголовки (`Upgrade`, `Connection`) и
увеличенные таймауты чтения/записи. Если сертификат ещё не выпущен, временно
отключите блок `listen 443` или используйте самоподписанный сертификат.

Не публикуйте порт 8080 напрямую; в firewall оставьте только 22/80/443:

```bash
sudo ufw allow OpenSSH
sudo ufw allow 'Nginx Full'
sudo ufw enable
```

## 6. Docker (опционально)

```bash
docker build -t spchat .
docker run -d --name spchat \
  -p 127.0.0.1:8080:8080 \
  -v "$PWD/config.toml:/etc/spchat/config.toml:ro" \
  -v spchat-data:/data \
  spchat
```

В конфиге для контейнера укажите, например:

```toml
database = "/data/spchat.db"
listen = "0.0.0.0:8080"
public_url = "https://chat.example.com"
```

Контейнер работает от непривилегированного пользователя, healthcheck —
`/healthz`.

## 7. Резервное копирование

SQLite работает в WAL-режиме. Надёжный способ снять копию без остановки:

```bash
sudo mkdir -p /var/backups/spchat
sudo sqlite3 /var/lib/spchat/spchat.db \
  ".backup '/var/backups/spchat/spchat-$(date +%F-%H%M).db'"
```

Добавьте это в cron (например, каждый час/день) и храните копии вне сервера.
Файлы `spchat.db-wal` и `spchat.db-shm` отдельно копировать не нужно, если
используется `.backup`. Не копируйте живой `.db` простым `cp` без остановки.

Восстановление: остановить сервис, заменить файл базы, запустить сервис.

## 8. Обновление

```bash
sudo systemctl stop spchat
sudo cp spchat /opt/spchat/spchat
sudo systemctl start spchat
```

Миграции SQLite применяются автоматически при запуске. Перед обновлением
сделайте резервную копию.

## 9. Мониторинг и логи

- `GET /healthz` возвращает `ok`/`200`.
- Логи — в stdout/stderr, их собирает journald (`journalctl -u spchat`).
- Административные действия пишутся в таблицу `admin_log` и видны в
  «Админка» → «Журнал».
- Для проверки WebSocket из браузера используйте DevTools → Network → WS.
  Если соединение не поднимается через прокси, проверьте заголовки `Upgrade`
  и `Connection` в nginx.

## 10. Почта и восстановление пароля

В `config.example.toml` предусмотрены поля `smtp_*`. Они включают страницу
«Забыл пароль»: пользователь получает письмо со ссылкой, действующей один час.
Используйте, например, порт 587 (STARTTLS). Храните пароль только в файле
конфигурации с правами `640 root:spchat`. Если почта не настроена, ссылка
«Забыл пароль» сообщает об этом, а пользователи могут сменить пароль в профиле
или администратор — сбросить его через админку.

## 11. Восстановление после сбоя

- Сервис перезапускается автоматически (`Restart=on-failure`).
- Если база повреждена, восстановите последнюю резервную копию.
- Проверьте права: каталог `/var/lib/spchat` должен быть доступен на запись
  пользователю `spchat`.
- Для диагностики запуска можно временно выполнить бинарник вручную:
  `sudo -u spchat /opt/spchat/spchat -config /etc/spchat/config.toml`.
