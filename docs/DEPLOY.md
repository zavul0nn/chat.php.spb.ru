# Развёртывание chat.php.spb на Linux VPS

Схема ручного варианта: **nginx** (TLS, WebSocket-прокси) → systemd-сервис
**chat.php.spb** на `127.0.0.1:8080` → файл SQLite.

## Быстрая автоматическая установка

Если нужен чат в Docker и автоматическая настройка nginx/HTTPS, используйте
`install.sh` (Debian 12 / Ubuntu 22.04+, root, домен уже указывает на сервер):

```bash
git clone https://github.com/zavul0nn/chat.php.spb.ru.git chat.php.spb
cd chat.php.spb
sudo ./install.sh --domain chat.example.com --owner ВашНик --email you@example.com
```

Или без клонирования:

```bash
curl -fsSL https://raw.githubusercontent.com/zavul0nn/chat.php.spb.ru/main/install.sh | sudo bash
```

Скрипт ставит только отсутствующие пакеты, собирает образ
`chat.php.spb:installer`, запускает контейнер `chat.php.spb`, пишет конфиг в
`/etc/chat.php.spb/config.toml`, данные — в `/var/lib/chat.php.spb`, настраивает
nginx и получает сертификат Let's Encrypt через `certbot/certbot` в Docker
(автопродление — systemd-таймер). Если Docker уже установлен, он не
переустанавливается; чужие контейнеры/образы/сети/тома не удаляются. Чужой
nginx-конфиг `chat.php.spb` и активный/включённый systemd-сервис
`chat.php.spb.service` не перезаписываются — установщик остановится с
объяснением. Параметры и ограничения — в [README](../README.md).

Ниже описан ручной вариант (systemd, без Docker).

## 1. Требования

- Linux VPS (Debian 12 / Ubuntu 22.04+ или аналогичный).
- Домен и доступ к портам 80/443.
- Go 1.25.3+ для сборки (или готовый бинарник).
- nginx, systemd; для HTTPS — актуальный Certbot с nginx-плагином.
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
- `/var/lib/chat.php.spb/music/` — загруженные аудиофайлы (создаётся автоматически).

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

Установите nginx и **актуальный** Certbot с nginx-плагином (например,
snap-версию). Пакет `certbot` 2.x из Debian 12 / Ubuntu 22.04 может быть уже
несовместим с текущим API Let's Encrypt; для автоматической установки
используйте [install.sh](../install.sh), который запускает свежий Certbot в
Docker. Затем:

```bash
sudo cp deploy/nginx.bootstrap.conf.example /etc/nginx/sites-available/chat.php.spb
sudo sed -i 's/chat.example.com/ваш.домен/g' /etc/nginx/sites-available/chat.php.spb
sudo ln -s /etc/nginx/sites-available/chat.php.spb /etc/nginx/sites-enabled/chat.php.spb
sudo nginx -t
```

Для сертификата Let's Encrypt (команда предполагает, что `certbot` с
nginx-плагином уже установлен в актуальной версии):

```bash
sudo certbot --nginx -d ваш.домен
sudo nginx -t && sudo systemctl reload nginx
```

Заготовка уже содержит WebSocket-заголовки (`Upgrade`, `Connection`) и
увеличенные таймауты чтения/записи. Certbot с nginx-плагином добавит
TLS-блок. Готовый TLS-пример для справки — `deploy/nginx.conf.example`.
В обеих заготовках уже стоит `client_max_body_size 55m;` — это нужно для
загрузки треков до 50 МБ. Если используете собственный конфиг nginx, добавьте
эту директиву в `server` вручную.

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

Загруженные треки лежат в `/var/lib/chat.php.spb/music/`; их тоже стоит
копировать в резервные копии, например:

```bash
if [ -d /var/lib/chat.php.spb/music ]; then
  sudo tar -C /var/lib/chat.php.spb -czf \
    "/var/backups/chat.php.spb/music-$(date +%F-%H%M).tar.gz" music
fi
```

В Docker-варианте база и музыка находятся в volume `/data`; копируйте его
средствами Docker или останавливайте контейнер перед копированием.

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
