# Развёртывание chat.php.spb на Linux VPS

Схема: **nginx** (TLS, статика, WebSocket-прокси) → **chat.php.spb** на
`127.0.0.1:8080` → файл SQLite. Всё работает под отдельным пользователем.

## 1. Требования

- Linux VPS (Debian 12 / Ubuntu 22.04+ или аналогичный).
- Домен и доступ к портам 80/443.
- Go 1.25.3+ для сборки (или готовый бинарник).
- nginx, systemd, при желании certbot.
- Пакет `sqlite3` для резервных копий.

Сборка **не требует CGO**:

```bash
GOTOOLCHAIN=local CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o chat.php.spb ./cmd/chat.php.spb
```

Можно собрать локально (в том числе на Windows) и скопировать бинарник на сервер.

## 2. Пользователь и каталоги

```bash
sudo useradd --system --home-dir /var/lib/chat.php.spb --shell /usr/sbin/nologin chatphpspb
sudo mkdir -p /opt/chat.php.spb /etc/chat.php.spb /var/lib/chat.php.spb
sudo chown -R chatphpspb:chatphpspb /var/lib/chat.php.spb
sudo chmod 750 /var/lib/chat.php.spb
```

Технический пользователь ОС — `chatphpspb` (без точек), чтобы systemd и Docker
корректно принимали имя. Каталоги, сервис и бинарник называются `chat.php.spb`.

- `/opt/chat.php.spb/chat.php.spb` — бинарник.
- `/etc/chat.php.spb/config.toml` — конфигурация.
- `/var/lib/chat.php.spb/chat.php.spb.db` — база.

## 3. Конфигурация

```bash
sudo cp config.example.toml /etc/chat.php.spb/config.toml
sudo chown root:chatphpspb /etc/chat.php.spb/config.toml
sudo chmod 640 /etc/chat.php.spb/config.toml
```

Отредактируйте:

```toml
listen = "127.0.0.1:8080"
database = "/var/lib/chat.php.spb/chat.php.spb.db"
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
sudo cp chat.php.spb /opt/chat.php.spb/chat.php.spb
sudo chown root:root /opt/chat.php.spb/chat.php.spb
sudo chmod 755 /opt/chat.php.spb/chat.php.spb
sudo cp deploy/chat.php.spb.service /etc/systemd/system/chat.php.spb.service
sudo systemctl daemon-reload
sudo systemctl enable --now chat.php.spb.service
```

Проверка:

```bash
systemctl status chat.php.spb.service
journalctl -u chat.php.spb.service -f
curl -fsS http://127.0.0.1:8080/healthz
```

Юнит запускает сервис от пользователя `chatphpspb`, пишет только в
`/var/lib/chat.php.spb`, включает базовую изоляцию systemd. Если бинарник лежит в
другом месте, поправьте `ExecStart`.

## 5. nginx и TLS

Установите nginx и certbot, затем:

```bash
sudo cp deploy/nginx.conf.example /etc/nginx/sites-available/chat.php.spb
sudo sed -i 's/chat.example.com/ваш.домен/g' /etc/nginx/sites-available/chat.php.spb
sudo ln -s /etc/nginx/sites-available/chat.php.spb /etc/nginx/sites-enabled/chat.php.spb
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
docker build -t chat.php.spb .
docker run -d --name chat.php.spb \
  -p 127.0.0.1:8080:8080 \
  -v "$PWD/config.toml:/etc/chat.php.spb/config.toml:ro" \
  -v chat.php.spb-data:/data \
  chat.php.spb
```

В конфиге для контейнера укажите, например:

```toml
database = "/data/chat.php.spb.db"
listen = "0.0.0.0:8080"
public_url = "https://chat.example.com"
```

Контейнер работает от непривилегированного пользователя, healthcheck —
`/healthz`.

## 7. Резервное копирование

SQLite работает в WAL-режиме. Надёжный способ снять копию без остановки:

```bash
sudo mkdir -p /var/backups/chat.php.spb
sudo sqlite3 /var/lib/chat.php.spb/chat.php.spb.db \
  ".backup '/var/backups/chat.php.spb/chat.php.spb-$(date +%F-%H%M).db'"
```

Добавьте это в cron (например, каждый час/день) и храните копии вне сервера.
Файлы `chat.php.spb.db-wal` и `chat.php.spb.db-shm` отдельно копировать не нужно, если
используется `.backup`. Не копируйте живой `.db` простым `cp` без остановки.

Восстановление: остановить сервис, заменить файл базы, запустить сервис.

## 8. Обновление

```bash
sudo systemctl stop chat.php.spb.service
sudo cp chat.php.spb /opt/chat.php.spb/chat.php.spb
sudo systemctl start chat.php.spb.service
```

Миграции SQLite применяются автоматически при запуске. Перед обновлением
сделайте резервную копию.

## 9. Мониторинг и логи

- `GET /healthz` возвращает `ok`/`200`.
- Логи — в stdout/stderr, их собирает journald (`journalctl -u chat.php.spb.service`).
- Административные действия пишутся в таблицу `admin_log` и видны в
  «Админка» → «Журнал».
- Для проверки WebSocket из браузера используйте DevTools → Network → WS.
  Если соединение не поднимается через прокси, проверьте заголовки `Upgrade`
  и `Connection` в nginx.

## 10. Почта и восстановление пароля

В `config.example.toml` предусмотрены поля `smtp_*`. Они включают страницу
«Забыл пароль»: пользователь получает письмо со ссылкой, действующей один час.
Используйте, например, порт 587 (STARTTLS). Храните пароль только в файле
конфигурации с правами `640 root:chat.php.spb`. Если почта не настроена, ссылка
«Забыл пароль» сообщает об этом, а пользователи могут сменить пароль в профиле
или администратор — сбросить его через админку.

## 11. Восстановление после сбоя

- Сервис перезапускается автоматически (`Restart=on-failure`).
- Если база повреждена, восстановите последнюю резервную копию.
- Проверьте права: каталог `/var/lib/chat.php.spb` должен быть доступен на запись
  пользователю `chat.php.spb`.
- Для диагностики запуска можно временно выполнить бинарник вручную:
  `sudo -u chatphpspb /opt/chat.php.spb/chat.php.spb -config /etc/chat.php.spb/config.toml`.
