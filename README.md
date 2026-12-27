# spchat

Современная переработка старого чата **chat.php.spb.ru** (PHP 4 + отдельный
демон): Go + WebSocket + SQLite, один процесс, один бинарник.

Дизайн намеренно повторяет оригинальный скин `def`: фиолетовая шапка `#9999cc`
с PHP-логотипом и `CHAT.PHP.SPB.RU`, белая панель входа с градиентной рамкой,
бежевые поля `#ffeecc`, классические кнопки `#666699`, Verdana/Arial 10pt,
таблицы и ссылки старого чата. Современная функциональность (WebSocket, сессии,
CSRF, argon2id) при этом сохранена.

## Скриншоты

Вход:

![Вход в чат](docs/screenshots/login.png)

Чат:

![Чат](docs/screenshots/chat.png)

Профиль и админка:

![Профиль](docs/screenshots/profile.png)
![Настройки чата](docs/screenshots/admin-settings.png)
![Комнаты](docs/screenshots/admin-rooms.png)

## Возможности

- Вход по паролю, гостевой вход, регистрация, «запомнить меня».
- Восстановление пароля по e-mail (токены, при настроенном SMTP).
- Профиль: анкета, e-mail, смена пароля, удаление аккаунта, личный статус.
- Оформление: стили ника и текста, подсветка своих сообщений и обращений,
  игнор чужого оформления, транслит, показ времени, уведомления.
- Комнаты (публичные и приватные), история, топик, список онлайн.
- Каталог «Люди», публичные анкеты, история своих сообщений.
- Публичные, приватные, `/me`, `/big`, `/away`, `/who`, `/ping`, `/pingall`.
- Смайлы, URL-ссылки, мат-фильтр, капс/повторы/флуд-детекторы, автобаны,
  баны по нику/доступу/хосту, антибан.
- Админка: пользователи, баны, администраторы, уровни прав, настройки,
  статистика, журнал действий, комнаты.
- Статистика: общие и личные счётчики, дни/месяцы, онлайн, пик онлайна,
  история входов и банов.
- Ретро-интерфейс без фреймов и ActiveX; WebSocket вместо опроса файлов.

## Быстрый старт

Требуется Go **1.25.3+**, Node.js для разработки не обязателен (фронтенд — plain
JS без сборки). Сборка без CGO.

```bash
git clone <repo> spchat
cd spchat
cp config.example.toml config.toml
# Укажите owner_nick = "ВашНик" и при необходимости public_url

GOTOOLCHAIN=local go build -o spchat ./cmd/spchat
./spchat -config config.toml
```

Откройте <http://127.0.0.1:8080>:

1. Зарегистрируйте ник, указанный в `owner_nick`.
2. Войдите — владелец получает уровень 1000.
3. Откройте «Админка» → «Настройки» и задайте название, топик, правила.

По умолчанию сервер слушает `127.0.0.1:8080`, база — `data/spchat.db`.
Без файла конфигурации используются значения по умолчанию.

## Конфигурация

`config.toml` (пример — `config.example.toml`):

| Параметр | Назначение |
|---|---|
| `listen` | Адрес HTTP-сервера, по умолчанию `127.0.0.1:8080`. В продакшене держите за nginx. |
| `database` | Файл SQLite; каталог создаётся автоматически. |
| `public_url` | Внешний адрес чата; при `https://` cookie получают `Secure`. |
| `cookie_name` | Имя сессионной cookie. |
| `trusted_proxies` | CIDR доверенных прокси для `X-Forwarded-For` / `X-Real-IP`. |
| `owner_nick` | Ник владельца (всегда уровень 1000, его нельзя забанить/удалить). |
| `smtp_addr`, `smtp_user`, `smtp_password`, `smtp_from` | SMTP для восстановления пароля и служебных писем. Без SMTP ссылка «Забыл пароль» сообщает, что восстановление не настроено. |

Остальные настройки чата (название, правила, доступы, детекторы, статистика)
хранятся в базе и меняются через админку.

## Развёртывание на Linux VPS

Пошаговая инструкция: [docs/DEPLOY.md](docs/DEPLOY.md). Кратко: бинарник в
`/opt/spchat`, конфиг в `/etc/spchat/config.toml`, база в `/var/lib/spchat`,
systemd-юнит из `deploy/spchat.service`, nginx с WebSocket-проксированием из
`deploy/nginx.conf.example`. Есть `Dockerfile`.

Пример systemd:

```bash
sudo useradd --system --home /var/lib/spchat --shell /usr/sbin/nologin spchat
sudo mkdir -p /opt/spchat /etc/spchat /var/lib/spchat
sudo cp spchat /opt/spchat/spchat
sudo cp config.example.toml /etc/spchat/config.toml
sudo chown -R spchat:spchat /var/lib/spchat
sudo cp deploy/spchat.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now spchat
```

## Данные и резервные копии

- Вся база — в одном файле SQLite (`database` в конфиге).
- Для резервной копии удобно использовать `sqlite3`:
  ```bash
  sqlite3 /var/lib/spchat/spchat.db ".backup '/var/backups/spchat-$(date +%F).db'"
  ```
  либо остановить сервис и скопировать файл.
- Старые данные из PHP-чата **не переносятся** — база создаётся с нуля.

## Разработка

```bash
GOTOOLCHAIN=local go test ./...
GOTOOLCHAIN=local go build ./...
```

Структура:

- `cmd/spchat` — точка входа.
- `internal/server` — HTTP-шаблоны, вход/регистрация/профиль, админка.
- `internal/chat` — WebSocket-хаб, команды, доставка сообщений.
- `internal/moderation` — форматирование, смайлы, мат-фильтр, детекторы, баны.
- `internal/store` — SQLite и миграции.
- `internal/settings` — настройки чата в БД.
- `internal/domain` — ники, профили, права, пользовательские настройки.
- `web/` — встроенные шаблоны и статика.

Аудит исходного чата и демона: `docs/analysis/`. План: `docs/PLAN.md`.

## Лицензия и атрибуция

Идея, дизайн и исходный чат **chat.php.spb.ru** — Дмитрий Бородин
(Санкт-Петербург), 2001–2003. Современная реализация — независимая переработка;
оригинальные графика и логотип используются как элементы аутентичного
оформления. Перед публичным распространением проверьте условия лицензии
исходного чата.
