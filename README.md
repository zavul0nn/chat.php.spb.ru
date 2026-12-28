# chat.php.spb

**chat.php.spb.ru** — тот самый чат Дмитрия Бородина, переписанный на современный
стек: Go + WebSocket + SQLite. Один процесс, один бинарник, без CGO и без
внешних сервисов; все данные — в локальном SQLite.

## История

Это тот самый чат **chat.php.spb.ru**, созданный Дмитрием Бородиным в 2001–2003
годах. Эпоха прошла, но многие питают тёплые чувства к тому времени. Поэтому
чат был переписан на современный язык и современные технологии — с сохранением
духа, команд, атмосферы и аутентичного оформления. Проект живёт и со временем
будет дополняться.

Оформление намеренно повторяет оригинальный скин `def`: фиолетовая шапка
`#9999cc` с PHP-логотипом и `CHAT.PHP.SPB.RU`, белая панель входа с
градиентной рамкой, бежевые поля `#ffeecc`, классические кнопки `#666699`,
Verdana/Arial 10pt, таблицы и ссылки старого чата. Современная
функциональность (WebSocket, сессии, CSRF, argon2id) при этом сохранена.

По всем вопросам и пожеланиям пишите в Telegram:
[@zavulonn18](https://t.me/zavulonn18).

Исходники и обновления:
[github.com/zavul0nn/chat.php.spb.ru](https://github.com/zavul0nn/chat.php.spb.ru).

## Скриншоты

Вход:

![Вход в чат](docs/screenshots/login.png)

Чат:

![Чат](docs/screenshots/chat.png)

Загрузка окна сообщений:

![Загрузка чата](docs/screenshots/chat-loading.png)

Смайлы QIP:

![Смайлы QIP](docs/screenshots/smiles-qip.png)

Быстрая строка последних и часто используемых смайлов:

![Быстрая строка смайлов](docs/screenshots/smiles-quick.png)

Музыка:

![Музыка](docs/screenshots/music.png)

История событий:

![История событий](docs/screenshots/events.png)

Профиль и админка:

![Профиль](docs/screenshots/profile.png)
![Настройки пользователя](docs/screenshots/admin-user-settings.png)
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
- Матрица уведомлений/звука/истории по типам событий и окно истории событий.
- Смайлы: 15 классических + 98 QIP-смайлов; строка последних и часто
  используемых (запоминается в браузере), кнопка скрытия панели; полный набор
  — в «Дополнительных командах».
- Расширенная палитра шрифтов и цветов KNG; теги `[b]`, `[i]`, `[u]` и панель
  форматирования с кнопками «Ж», «К», «Ч» и «Транслит»; праздничный баннер
  над топиком в праздничные дни.
- Фото в анкетах: загрузка JPEG/PNG/GIF (до 5 МБ на фото и 20 МБ на альбом),
  галерея, сортировки, оценки, комментарии и удаление; список «кто смотрел
  анкету»; графические ники в сообщениях и списке онлайн.
- Музыкальная библиотека в том же ретро-окне, что и смайлы: разделы, загрузка
  mp3/ogg/m4a/wav до 50 МБ, общий эфир для всех комнат и сообщение-плеер от
  администратора. Любой посетитель может заказать трек (не более 10 активных
  заказов на пользователя) или оставить заявку на добавление песни со ссылкой
  (не более 10 активных заявок). Общее число заказов и заявок в очереди не
  ограничено.
  Администратор с правом `music` (по умолчанию 300) включает или отклоняет
  заказы, принимает заявки, загружает, редактирует и убирает треки, управляет
  разделами. Воспроизведение — только по кнопке «Плей», без автоперехода.
- Правая колонка: высота окон «Сейчас в чате» и «Дополнительные команды»
  меняется перетаскиванием разделителя мышью или стрелками клавиатуры;
  выбранная высота запоминается в браузере.
- URL-ссылки, мат-фильтр, капс/повторы/флуд-детекторы, автобаны,
  баны по нику/доступу/хосту, антибан.
- Админка: пользователи, баны, администраторы, уровни прав, настройки,
  статистика, журнал действий, комнаты.
- Админское редактирование персональных настроек пользователя: оформление,
  статусы, события и игнор-лист.
- Staff-уведомления в чат о ручных банах, обходах и действиях с
  администраторами.
- Совместимый текстовый публичный API `/pub.php` (`c=list`, `c=last`).
- Статистика: общие и личные счётчики, дни/месяцы, онлайн, пик онлайна,
  история входов и банов.
- Готовность к VPS: Dockerfile, systemd-юнит, пример nginx с WebSocket.
- Автоустановщик `install.sh`: Docker-контейнер, конфиг, nginx и HTTPS-сертификат.
- Ретро-загрузка основного окна сообщений: шкала прогресса и надпись
  «Идёт загрузка чата…» примерно на 5 секунд, как в старом чате.
- Лента последних публичных сообщений на главной странице с автообновлением
  раз в 5 секунд; приватные и служебные сообщения в неё не попадают.
- Ретро-интерфейс без фреймов и ActiveX; WebSocket вместо опроса файлов.

## Установка

### Что понадобится

- **Go 1.25.3+** для сборки из исходников. C-компилятор не нужен:
  SQLite-драйвер чистый Go, сборка идёт с `CGO_ENABLED=0`.
- **Node.js не обязателен** — фронтенд на plain JS, без сборщика.
- **SQLite-клиент** не нужен для работы; он пригодится только для резервных
  копий (`sqlite3`).
- Для публикации в интернете — Linux VPS, домен, nginx и systemd. Подробная
  инструкция: [docs/DEPLOY.md](docs/DEPLOY.md).
- Для Docker — установленный Docker (образ собирается из приложенного
  `Dockerfile`).

### Автоматическая установка на VPS

Для Debian 12 / Ubuntu 22.04+ с доменом, который уже указывает A/AAAA-записью
на сервер, и открытыми портами 80/443. Go на VPS не нужен: образ собирается в
Docker. Запускать от root.

Для клонирования нужен `git`, для установки одной командой — `curl`. На
минимальном VPS: `sudo apt-get update && sudo apt-get install -y git curl`.

Из клона репозитория:

```bash
git clone https://github.com/zavul0nn/chat.php.spb.ru.git chat.php.spb
cd chat.php.spb
sudo ./install.sh --domain chat.example.com --owner ВашНик --email you@example.com
```

Или одной командой (скрипт сам спросит домен, ник владельца и e-mail и
склонирует проект в `/opt/chat.php.spb/src`):

```bash
curl -fsSL https://raw.githubusercontent.com/zavul0nn/chat.php.spb.ru/main/install.sh | sudo bash
```

Дополнительные параметры: `--port 8090` (если 8080 занят), `--no-firewall`
(не добавлять правила UFW).

Что делает установщик:

- ставит только отсутствующие пакеты (`docker.io`, `nginx`, `git`);
  если Docker уже установлен, не переустанавливает и не перенастраивает его;
  если его демон не запущен — останавливается и просит запустить вручную;
- собирает образ `chat.php.spb:installer` и запускает собственный контейнер
  `chat.php.spb` с метками `com.chatphpspb.installer=true`. Чужие контейнеры не
  останавливаются и не удаляются; очистка образов, сетей и томов не
  выполняется;
- пишет `/etc/chat.php.spb/config.toml` (владелец, `public_url`,
  `listen = 127.0.0.1:<порт>`, путь к БД) и хранит базу в
  `/var/lib/chat.php.spb`;
- настраивает nginx, получает сертификат Let's Encrypt через актуальный
  Docker-образ `certbot/certbot` (webroot) и включает ежедневное автопродление
  systemd-таймером; при активном UFW открывает 80/tcp и 443/tcp;
- не перезаписывает чужой nginx-конфиг с именем `chat.php.spb` и не трогает
  активный/включённый systemd-сервис `chat.php.spb.service`; при конфликте
  останавливается с объяснением.

Чат работает в Docker; nginx — системный пакет хоста, Certbot запускается в
Docker. После установки зарегистрируйте ник владельца на
`https://ваш.домен/register` — он автоматически получит уровень 1000.
Повторный запуск установщика обновляет образ и контейнер, сохраняя базу и
остальные контейнеры.

### Сборка из исходников

Linux / macOS:

```bash
git clone https://github.com/zavul0nn/chat.php.spb.ru.git chat.php.spb
cd chat.php.spb
cp config.example.toml config.toml
# откройте config.toml и задайте owner_nick, listen и public_url
GOTOOLCHAIN=local CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o chat.php.spb ./cmd/chat.php.spb
./chat.php.spb -config config.toml
```

Windows (PowerShell):

```powershell
git clone https://github.com/zavul0nn/chat.php.spb.ru.git chat.php.spb
cd chat.php.spb
Copy-Item config.example.toml config.toml
# откройте config.toml и задайте owner_nick, listen и public_url
$env:GOTOOLCHAIN = "local"
go build -o chat.php.spb.exe ./cmd/chat.php.spb
.\chat.php.spb.exe -config config.toml
```

Если сервер запущен без `-config`, используются значения по умолчанию:
`listen = "127.0.0.1:8080"`,
база — `data/chat.php.spb.db`, но владелец не будет назначен.

После запуска откройте <http://127.0.0.1:8080>. Проверка сервиса:

```bash
curl -fsS http://127.0.0.1:8080/healthz
# ok
```

Каталог базы и сама база создаются автоматически при первом запуске. Для
локальной сети можно указать `listen = "0.0.0.0:8080"`, но не публикуйте этот
порт напрямую в интернет — для продакшена используйте nginx.

### Docker

Соберите образ:

```bash
docker build -t chat.php.spb .
```

Для контейнера нужен отдельный конфиг: внутри контейнера сервер должен слушать
`0.0.0.0`, а база должна лежать на volume `/data`. Создайте, например,
`config.docker.toml`:

```toml
listen = "0.0.0.0:8080"
database = "/data/chat.php.spb.db"
public_url = "https://chat.example.com"
owner_nick = "ВашНик"
```

Запуск (порт опубликован только на loopback — снаружи его закрывает nginx):

```bash
docker run -d --name chat.php.spb --restart unless-stopped \
  -p 127.0.0.1:8080:8080 \
  -v "$PWD/config.docker.toml:/etc/chat.php.spb/config.toml:ro" \
  -v chat.php.spb-data:/data \
  chat.php.spb
```

Проверьте логи и healthcheck:

```bash
docker logs -f chat.php.spb
curl -fsS http://127.0.0.1:8080/healthz
```

Без `listen = "0.0.0.0:8080"` сервер в контейнере слушает только loopback и
будет недоступен через проброшенный порт. При работе за обратным прокси
убедитесь, что адрес прокси входит в `trusted_proxies`.

### Linux VPS

Полная пошаговая инструкция — [docs/DEPLOY.md](docs/DEPLOY.md). Кратко:

1. Соберите статический бинарник (можно на своей машине и скопировать на VPS):

   ```bash
   GOTOOLCHAIN=local CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o chat.php.spb ./cmd/chat.php.spb
   ```

2. На сервере создайте пользователя и каталоги:

   ```bash
   sudo useradd --system --home-dir /var/lib/chat.php.spb --shell /usr/sbin/nologin chatphpspb
   sudo mkdir -p /opt/chat.php.spb /etc/chat.php.spb /var/lib/chat.php.spb
   sudo chown -R chatphpspb:chatphpspb /var/lib/chat.php.spb
   sudo chmod 750 /var/lib/chat.php.spb
   ```

   Пользователь ОС называется `chatphpspb` (без точек) — это техническое имя,
   чтобы systemd и Docker корректно его принимали. Каталоги, сервис, бинарник и
   отображаемое название — `chat.php.spb`.

3. Скопируйте бинарник и конфиг:

   ```bash
   sudo cp chat.php.spb /opt/chat.php.spb/chat.php.spb
   sudo chown root:root /opt/chat.php.spb/chat.php.spb
   sudo chmod 755 /opt/chat.php.spb/chat.php.spb
   sudo cp config.example.toml /etc/chat.php.spb/config.toml
   sudo chown root:chatphpspb /etc/chat.php.spb/config.toml
   sudo chmod 640 /etc/chat.php.spb/config.toml
   sudo editor /etc/chat.php.spb/config.toml
   ```

   В `/etc/chat.php.spb/config.toml` обязательно задайте:

   ```toml
   listen = "127.0.0.1:8080"
   database = "/var/lib/chat.php.spb/chat.php.spb.db"
   public_url = "https://chat.example.com"
   owner_nick = "ВашНик"
   trusted_proxies = ["127.0.0.1/8", "::1/128"]
   ```

4. Установите systemd-юнит:

   ```bash
   sudo cp deploy/chat.php.spb.service /etc/systemd/system/chat.php.spb.service
   sudo systemctl daemon-reload
   sudo systemctl enable --now chat.php.spb.service
   sudo systemctl status chat.php.spb.service
   ```

5. Настройте nginx и TLS:

   > Для HTTPS проще использовать `install.sh`: он получает сертификат
   > актуальным Certbot в Docker. В ручном варианте ниже нужен уже
   > установленный актуальный Certbot; пакет `certbot` 2.x из Debian 12 /
   > Ubuntu 22.04 может быть несовместим с текущим API Let's Encrypt.

   ```bash
   sudo cp deploy/nginx.bootstrap.conf.example /etc/nginx/sites-available/chat.php.spb
   sudo sed -i 's/chat.example.com/ваш.домен/g' /etc/nginx/sites-available/chat.php.spb
   sudo ln -s /etc/nginx/sites-available/chat.php.spb /etc/nginx/sites-enabled/chat.php.spb
   sudo nginx -t
   sudo systemctl reload nginx
   sudo certbot --nginx -d ваш.домен
   ```

   HTTP-заготовка уже содержит WebSocket-заголовки; Certbot с nginx-плагином
   добавит TLS. После выпуска сертификата убедитесь, что `public_url`
   начинается с `https://`. Готовый TLS-пример для справки —
   `deploy/nginx.conf.example`.
   Подробности по firewall, TLS и резервным копиям — в
   [docs/DEPLOY.md](docs/DEPLOY.md).

## Как назначить себя владельцем и администратором

Владелец — это не отдельная учётная запись и не пользователь с паролем по
умолчанию. Владельцем становится **зарегистрированный ник**, указанный в
конфиге:

```toml
owner_nick = "ВашНик"
```

Порядок действий:

1. Укажите свой ник в `owner_nick` в `config.toml` (в Docker — в
   примонтированном `config.docker.toml`).
2. Перезапустите сервер: `systemctl restart chat.php.spb.service`, `docker restart chat.php.spb` или
   снова запустите `./chat.php.spb -config config.toml`.
3. Зарегистрируйте этот ник на сайте или войдите в уже существующий аккаунт.
   Ник сравнивается без учёта регистра.
4. После входа этот аккаунт автоматически получает уровень **1000** и видит
   раздел «Админка». Пароль/почта администратора не создаются — используется
   обычный аккаунт.

Что важно знать:

- Без `owner_nick` владелец не назначается, и управлять чатом через веб-интерфейс
  будет некому. Изменение `owner_nick` применяется после перезапуска сервера.
- Владелец неуязвим: его нельзя забанить, удалить или отредактировать через
  админку. Этот ник всегда определяется конфигом.
- Другие администраторы назначаются только из **зарегистрированных**
  пользователей: «Админка» → «Администраторы» → выбрать пользователя → задать
  уровень доступа. Уровень нового администратора должен быть ниже уровня
  владельца.
- Уровни и пороги прав (кто что может) настраиваются в «Админка» → «Права».
  Остальные настройки чата — название, правила, детекторы, комнаты — хранятся
  в базе и меняются через админку.

## Конфигурация

`config.toml` (пример — `config.example.toml`):

| Параметр | Назначение |
|---|---|
| `listen` | Адрес HTTP-сервера, по умолчанию `127.0.0.1:8080`. В продакшене держите за nginx. |
| `database` | Файл SQLite; каталог создаётся автоматически. |
| `public_url` | Внешний адрес чата; при `https://` cookie получают `Secure`. |
| `cookie_name` | Имя сессионной cookie. |
| `trusted_proxies` | CIDR доверенных прокси для `X-Forwarded-For` / `X-Real-IP`. |
| `owner_nick` | Ник владельца (уровень 1000, его нельзя забанить/удалить). Требует перезапуска после изменения. |
| `smtp_addr`, `smtp_user`, `smtp_password`, `smtp_from` | SMTP для восстановления пароля и служебных писем. Без SMTP ссылка «Забыл пароль» сообщает, что восстановление не настроено. |

Остальные настройки чата (название, правила, доступы, детекторы, статистика)
хранятся в базе и меняются через админку.

## Данные и резервные копии

- Вся база — в одном файле SQLite (`database` в конфиге).
- Загруженные аудиофайлы хранятся в подкаталоге `music/` рядом с базой
  (например, `/var/lib/chat.php.spb/music/`, в Docker — `/data/music/`).
  Включайте его в резервные копии. В сам репозиторий аудиофайлы не входят:
  администратор загружает их через интерфейс.
- Для загрузки треков до 50 МБ nginx должен пропускать тело запроса не меньше
  55 МБ (`client_max_body_size`); примеры конфигурации и установщик уже
  настроены на это значение.
- Для резервной копии удобно использовать `sqlite3`:

  ```bash
  sqlite3 /var/lib/chat.php.spb/chat.php.spb.db ".backup '/var/backups/chat.php.spb-$(date +%F).db'"
  ```

  либо остановить сервис и скопировать файл.
- Старые данные из PHP-чата **не переносятся** — база создаётся с нуля.
- При обновлении замените бинарник и перезапустите сервис; миграции SQLite
  применяются автоматически при запуске. Перед обновлением сделайте резервную
  копию.

## Разработка

```bash
GOTOOLCHAIN=local go test ./...
GOTOOLCHAIN=local go build ./...
```

Структура:

- `cmd/chat.php.spb` — точка входа.
- `internal/server` — HTTP-шаблоны, вход/регистрация/профиль, админка.
- `internal/chat` — WebSocket-хаб, команды, доставка сообщений.
- `internal/moderation` — форматирование, смайлы, мат-фильтр, детекторы, баны.
- `internal/store` — SQLite и миграции.
- `internal/settings` — настройки чата в БД.
- `internal/domain` — ники, профили, права, пользовательские настройки.
- `web/` — встроенные шаблоны и статика.
- `tools/module_inventory.py` — сканер legacy-модулей и генератор каталога
  `docs/modules/` (для работы чата не требуется).
- `install.sh` — автоустановщик Docker/nginx/HTTPS для Debian/Ubuntu.

Аудит исходного чата и демона: `docs/analysis/`. План: `docs/PLAN.md`.
Подготовка legacy-модулей и очередь интеграции:
[docs/modules/ROADMAP.md](docs/modules/ROADMAP.md).

## Обратная связь

По всем вопросам, ошибкам и пожеланиям — в Telegram:
**[@zavulonn18](https://t.me/zavulonn18)**.

## Лицензия и атрибуция

Идея, дизайн и исходный чат **chat.php.spb.ru** — Дмитрий Бородин
(Санкт-Петербург), 2001–2003. Современная версия — переписанный чат, развивающий
идеи оригинала на Go, WebSocket и SQLite; оригинальные графика и логотип
используются как элементы аутентичного оформления. Перед публичным
распространением проверьте условия лицензии исходного чата.

Смайлы QIP — тема QIP-pidgin из Debian-пакета `gaim-themes` 0.2-3
(`GPL-2.0+`); см. [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

Идеи модулей «Вывод сообщений на Главную страницу» и «Музыка для чата» —
Sergey_KNG / kenigs.info; см. [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
