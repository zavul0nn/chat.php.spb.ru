# 04. Демон чата (TCL → spdaemon): функции, протокол, паритет

Источники: `_ref/dima_chat.conf.utf8.txt`, `_ref/spdaemon-src-utf8/` (C++/Boost, `chat_*`, `http_*`, `filter_*`, `statistics_*`, `frontend_*`, `conf/spdaemon.conf`), а также PHP-часть `chat-php-spb-ru-04/www/` (`__main.php`, `src/msg.php`, `src/msgpost.php`, `frame_irc.php`, `cron.php`), которая формирует вход демона. TCL `chat.tbc` не анализировался.

## 1. Как браузер и PHP общались с демоном

Схема: **браузер → PHP (HTTP POST/GET, сессия, запись в chat.txt) → демон (читает chat.txt) → браузер (HTTP-стрим в iframe)**.
Обратной записи из браузера в демон нет: у демона только один «вход» — файл `www-chat/chat.txt`, и один «выход» — HTTP-поток в iframe.

- Вход в чат: PHP-страница (`chat.php`) создаёт iframe, `frame_irc.php` редиректит его на
  `http://<wwwhost>:<wwwport>/cpsr460/<wwwhost>_<wwp>.php?&PHPSESSID=<32hex>&` — путь легаси-формата, демон его не проверяет и не использует; `$asess = '&PHPSESSID=...&'` (`__main.php:1696`).
- Демон принимает **только GET**. Из URL берётся только query-параметр `PHPSESSID`; проверяются длина 32 и алфавит `[0-9a-fA-F]` (`chat_connection_dispatcher.cpp:131-153`, `conf/spdaemon.conf:45-49`). Путь и метод проверяются; POST → 400.
- Ответ: `HTTP/1.1 200 OK`, `Content-Type: text/html`, `Connection: close`, `Pragma/Cache-Control: no-cache`, `Server: spdaemon/…`, **без Content-Length и без chunked** — браузер читает тело до закрытия TCP (`http_response` берёт версию по умолчанию 1.1, `http_version.cpp:37-42`). Тело — поток HTML-фрагментов, после каждого пишется CRLF (`http_server_connection.cpp:233-243`, CHANGES 0.1.10).
- В начало потока демон шлёт: HTML-комментарий-баннер, затем файл `www/z-channel.html` (бутстрап фрейма: `_i/_j/_p/_u`, `s()`, `s2()`), затем `<script>` с подменой `document.domain` (если соединение не через frontend). Если `antivirus_hack` включён (или передан в GET) — заголовки не отправляются вовсе, тело начинается сразу с баннера (`chat_connection_dispatcher.cpp:173-231`, `conf:30,67-80`).
- Авторизация: после разбора URL демон ищет файл `www-sess/<PHPSESSID>`. Нет файла → браузеру отправляется `reload_irc_frame` (перезагрузка PHP-фрейма, который пересоздаст сессию) и соединение закрывается. Валидации содержимого/пароля нет — доверяет PHP.
- Файл сессии `www-sess/<sid>` пишет PHP (`write_www_sess`, `__other.php:1033`): 16 полей через `\x02`:
  `nickname, access, addr, host, sex, auth, skin, browser, status, usernum, away, say(last-activity), nick_css, nick_html, time, ignores` (+ поле 16 `room`, в этой версии PHP не пишет → `main`). Демон читает файл при первом появлении сессии/входе (`chat_session.cpp`, `chat_user_manager.cpp:66-88`) и удаляет его, когда пользователь выходит или теряет соединение (`chat_user.cpp:112-126, 263-270`).
- PHP «трогает» mtime файла сессии (`frame_list.php`, `frame_kbdnull.php`, `n.php`) как признак жизни; `cmd.php` считает `file_exists(www-sess/<sid>)` признаком «соединение есть».
- `www-chat/chat.txt` — очередь сообщений PHP→демон. PHP дописывает строку под flock, разделитель записи `\x01\n` (`src/msg.php:11-24`); демон читает локальный файл через inotify/kqueue/polling и режет по `\x01`, игнорируя `\r\n` (`chat_data_file.cpp:70-94`), при старте файл очищается (`clean_file`), по достижении `max_size` — усекается (`chat_data_reader.cpp`).
- `www-chat/userlist.tmp`, `banlist.tmp` и прочие `chat.txt`-соседи — внутренние файлы PHP; демон их не читает и не пишет. Он держит онлайн-список только в памяти и отдаёт его клиенту при подключении.
- Файлы, которые пишет демон: `www-server/runstatus.tmp` (метка времени, каждые 15 с), `stats.tmp` (300 с), `traffic.tmp` (5-минутные срезы за сутки), `ignorelist.tmp` (заблокированные IP, раз в 60 с), `dimachat.pid`. Читает: `www-chat/chat.txt`, `www-sess/*`, `www-conf/topic.html`, `www/rooms.txt`, `www/skin/<skin>/msg_join_*.txt`, `msg_part_*.txt`, `www/z-channel.html`.

## 2. Что делает демон

1. **Приём соединений**: слушает один/несколько адресов (`listen …:8888`), таймаут на чтение HTTP-запроса 15 с, TCP_NODELAY. Глобального лимита `max-dcc` нет (в исходнике spdaemon не реализован); ограничения — на уровне ОС.
2. **IP-фильтр** (не путать с бан-масками ников): правила по IPv4-маске; при `max_connections` (одновременных онлайн-соединений с адреса) или `conn_per_minute` (скорость открытий, сглаженная) адрес блокируется на `block_duration`; факт блокировки сообщается админам скриптом `address_blocked` и в файл `ignorelist.tmp`. Снятие — командой `unignore <ip>`, решением админа в PHP. Заблокированные получают просто `close`, без тела. Хосты в трекере — до 4096 (LRU), забываются через 6 ч.
3. **Frontend-режим**: если соединение пришло с доверенного адреса (nginx на 127.0.0.1), реальный IP берётся из `X-Real-IP`, фильтр применяется к нему, `document.domain`-фикс не шлётся.
4. **Аутентификация по сессии**: наличие файла `www-sess/<sid>` (см. выше); `join` создаёт запись пользователя в комнате и рассылает всем событие входа.
5. **Список online**: хранится в памяти по сессиям; при подключении клиенту шлётся `top.userlist_init([...])` со строкой сессии каждого пользователя. Поля, помеченные в C++ «admin» (access, addr, host, browser, usernum, ignores), оборачиваются маркерами `<\x07…\x07>`; пользователям с `access >= admin.view_ip` маркеры снимаются, остальным вся вставка вырезается (`chat_message.cpp`, `chat_session.cpp:154-184`). При потере соединения демон раньше PHP узнаёт это (TCP write error), помечает пользователя `status=lost` и шлёт `_u`.
6. **Broadcast**: сообщения из `chat.txt` доставляются всем участникам **комнаты** (комнатная архитектура), с учётом игноров, прав и привата. Приват уходит только адресату. `s` и `a` — всем комнатам.
7. **Приват**: адресат задаётся session-id; флаг `nobuf` определяет, попадёт ли сообщение в историю.
8. **История (буфер)**: кольцо из `message_history` сообщений **на комнату**; при входе клиенту отправляется весь буфер (с фильтрацией по правам/игнорам), затем `end_of_buffer`, затем topic. В буфере лежат и private-сообщения, и join/leave-события (в «фоновой» форме). Очистка — команда `clear_history`; на диск не пишется, при рестарте теряется.
9. **Комнаты**: `rooms.txt` (строки `name|описание`, `#` — комментарий; пустой/отсутствующий → `main`) создаёт постоянные комнаты; неизвестные комнаты из `/join`/сессии создаются на лету и удаляются при опустошении. Смена комнаты шлёт leave с текстом `change_room` (с `{@room}`), затем `location.reload(true)` клиенту и join в новую. В PHP этой версии команд для комнат нет — фактически одна `main`.
10. **Таймеры**: ping — `<script>s()</script>` пользователю через 10 с после последней записи (таймер перезапускается при каждой отправке); `leave_timeout` 600 с — после потери соединения пользователь удаляется из комнаты и его `www-sess`-файл удаляется ещё раньше (сразу при ошибке записи); проверка живости по mtime session-файла — **не в демоне**, а в PHP (`cron.php`). Команда cron раз в 60 с сама делает HTTP GET на `http://<http_server>/<url>/crond.php` (редиректы поддерживаются) — это заменяет старый TCL-таймер `cron_php_run`; сам PHP-crond убивает «отвалившихся» и чистит лишние `www-sess/*`.
11. **Дубликаты окон**: при повторном подключении той же сессии старое соединение получает `messages.duplicate_windows` и закрывается, новое занимает место.
12. **Игноры**: пользовательский — по session-id отправителя (`i+`/`i-`, `*` — сбросить всё), действует, пока пользователь в комнате; глобальный «тотальный» (`t+`/`t-`) — на уровне сервера, сообщения игнорируемого session-id вообще не принимаются/не доставляются. Авто-снятия по времени (старые `ignore_clean`/`tignore_clean`) в spdaemon нет — этим управляет PHP. Игнор не действует на отправителей с `access >= admin.ignore`.
13. **Ограничения на сообщения**: в демоне нет лимитов длины, смайлов, транслита, caps/flood/ban по никам — всё это в PHP (`src/msgpost.php`, `msgmaxtext`, `checkflood`, бан-маски `banlist.tmp`, `cron_ban.php`). Демон пересылает уже готовый HTML как есть.
14. **Статистика**: счётчики соединений (всего, чат, ошибки, игнорированные), байты/сообщения in/out, разбивка по 5-минутным слотам за 24 ч; `stats.tmp`/`traffic.tmp` читает админка PHP. `runstatus.tmp` — heartbeat.
15. **Логи**: настраиваемые обработчики с severity (по умолчанию `spdaemon.log`, `error.log`, `warning.log`, `debug.log`), ротация по размеру с бэкапом.
16. **Shutdown/restart**: команды `shutdown <admin>`, `restart <admin>`, `lrestart`; в обоих случаях — сообщение всем (`server_restart` / `server_shutdown`), закрытие сессий с удалением их session-файлов, для restart — перечитывание `spdaemon.conf` и перезапуск сервера внутри процесса (PID не меняется). Немедленно, без задержки `time_shutdown`.
17. **Боты**: `botreg <sid>` помечает сессию как бота — при отключении не считается «lost», leave-таймер не запускается.
18. **CRON**: внутренний таймер только для HTTP-запроса `crond.php`, `runstatus`/статистики и ping/leave; перезапуск процесса/слежение за ним — задача внешнего PHP (`cron_run.php` смотрит на `runstatus.tmp`) или systemd.

## 3. Протокол

### 3.1. PHP → демон (строки в `chat.txt`, `src/msg.php`, `__main.php`)

| Код | Формат | Смысл |
|---|---|---|
| `*` | `* <sid> <html>` | общее сообщение от пользователя, в его комнату, буферизуется |
| `%` | `% <sid> <0|1> <html>` | приват адресату; `<1>` — не буферизовать (уведомления, ping) |
| `s` | `s <html>` | серверное сообщение всем комнатам, буферизуется |
| `a` | `a <access> <html>` | сообщение только пользователям с `access >= access` |
| `i+` / `i-` | `i+ <who_sid> <whom_sid>` (или `*`) | добавить/снять личный игнор |
| `t+` / `t-` | `t+ <sid>` / `t- *` | тотальный игнор |
| `#` | `# <command> …` | команда демону (см. ниже), без проверки прав в демоне |
| `/J` | `/J <sid> <time> <session-info через \x02>` | вход пользователя (PHP делает это при создании сессии) |
| `/P` | `/P <sid> <time> <html>` | выход/кик |
| `/S` | `/S <sid> <html>` | смена статуса |
| `/A` | `/A <sid> <html>` | away-сообщение |
| `/U` | `/U <sid> <type> <?> <value>` | смена флагов (тип: 1 connection, 2 status, 4 away, 8 access, 16 auth); PHP этой версии не использует |

Команды `#`: `clear_history`; `topic` / `topic_cron` (перечитать `topic.html` и разослать); `op <sid> <access>` / `deop <sid>`; `unignore <ip>`; `shutdown <admin>`; `restart <admin>`; `lrestart`; `loadskin <name>`; `botreg <sid>`; `join <sid> <room>`. (PHP-вызовы: `m_cmd()` из `admin.php`, `cmd_op.php`, `frame_list.php`, `msgpost.php`, `__other.php`; `m_no_admin()` в `msg.php` шлёт код `A`, которого парсер spdaemon не знает — мёртвый код.)

### 3.2. Демон → браузер (HTML-фрагменты в потоке iframe)

Демон сам генерирует только сервисные события; пользовательский контент — это готовые `<script>` от PHP, которые демон маршрутизирует.

- `<script>_i("q_allmsg"|"q_allmsgme"|"q_allmsgbig"|"q_privpost"|"q_privget"|"q_notice"|"q_modes"|"q_part"|"q_join", time, host, nick, css, nickhtml, params…)</script>` — построено PHP (`qm1()`/`msgs.php`), `_i` в `z-channel.html` вызывает `top._in(...)`.
- `<script>_j(type,"skinmsg",[<session-строка>])</script>` — вход: type 0 = только событие, 1 = событие+пользователь, 2 = только пользователь (userlist_init).
- `<script>_p(type,"skinmsg","nick",time,"partmsg")</script>` — выход/уход (0 событие, 1 событие+удалить, 2 удалить).
- `<script>_u(time,[["nick",type,"","","",""]])</script>` — изменение полей пользователя (битовая маска типов 1/2/4/8/16); используется для `lost`/`joined`/away/status/access/auth.
- `<script>top.userlist_init([...])</script>`, `<script>top.startevent=1</script>`, `<script>s()</script>` (ping), `<script>location.reload(true)</script>` (смена комнаты).
- Конфигурируемые вставки: `join_room` (при подключении), `end_of_buffer`, topic, `server_restart`/`server_shutdown`, `duplicate_windows`, `address_blocked`, `lost_connection` (текст в `_p`).
- Тексты join/leave берутся из файлов скина (`skin/<skin>/msg_join_{user,male,female}.txt`, `msg_part_*.txt`), выбираются случайно, кавычки → `&quot;`; скин по умолчанию `def`.

## 4. Настройки, влияющие на функциональность (default → в sample)

Старый `dima_chat.conf` конвертируется в `spdaemon.conf` при первом запуске (`config_generator.cpp`); далее используется только новый файл. Значения по умолчанию загрузчика — в скобках.

| Параметр | Default | Назначение |
|---|---|---|
| `listen` | — | адрес(а) приёма; в старом конфиге `wwwhost:wwwport` (127.0.0.1:8888) |
| `paths.url` | `""` | `wwp`, путь от корня сайта (для cron) |
| `paths.php` | `"../www"` | корень PHP-части (z-channel, rooms, skins) |
| `paths.logs` | `"logs"` | каталог логов |
| `paths.skin` | `"skin"` | каталог скинов |
| `paths.sess` | `"www-sess"` | session-файлы (имя = PHPSESSID) |
| `paths.chat` | `"www-chat"` | входная очередь `chat.txt` |
| `paths.conf` | `"www-conf"` | `topic.html` |
| `paths.server` | `"www-server"` | `runstatus.tmp`, `stats.tmp`, `traffic.tmp`, `ignorelist.tmp`, `dimachat.pid` |
| `intervals.ping` | `10` с | период `<script>s()</script>` (старое `idle1`, 9000 мс) |
| `intervals.cron` | `60` с | период GET `crond.php` (старое `cron_php_run`) |
| `intervals.status` | `15` с | период обновления `runstatus.tmp` |
| `intervals.statistics` | `300` с | период записи `stats.tmp`/`traffic.tmp` |
| `timeouts.leave` | `600` с | удаление пользователя после потери связи (старое `idle7`) |
| `timeouts.connect` | `15` с | таймаут чтения HTTP-запроса (старое `time_http`) |
| `antivirus_hack` | `false` | не слать HTTP-заголовки (обход антивирусного сканирования; можно включить в GET) |
| `message_history` | `50` | размер истории на комнату |
| `http_server` | `"127.0.0.1"` | куда демон ходит за `crond.php` (старый `wwwhost:http_port`) |
| `data.clean_file` | `true` | очищать `chat.txt` при старте |
| `data.max_size` | `10485760` | порог усечения `chat.txt` (старое `max_chat_size`, 1 МБ) |
| `admin.view_ip` | `100` | с какого access видны addr/host/browser/usernum |
| `admin.ignore` | `300` | с какого access игнор на отправителя не действует |
| `session.name` | `"PHPSESSID"` | имя GET-параметра |
| `session.alphabet` | `""` | допустимые символы sid (в sample — hex) |
| `session.length` | `32` | длина sid |
| `messages.*` | `""` / sample | join_room, change_room, server_restart, server_shutdown, address_blocked, end_of_buffer, lost_connection, duplicate_windows |
| `scripts.*` | `""` / sample | reload_irc_frame, reload_this_frame, document_domain |
| `filter.enabled` | `false` | IP-фильтр |
| `filter.list_size` | `4096` | размер трекера хостов |
| `filter.rule.*` | — | name, address, netmask, block_duration, conn_per_minute, max_connections |
| `frontend.enabled` | `false` | доверять `X-Real-IP` от прокси |
| `frontend.http_header` | `X-Real-IP` | заголовок реального IP |
| `frontend.address` | `127.0.0.1` | адреса(а) фронтенда |
| `logging.handler.*` | — | backup_log, max_size, filename, severity |

Старые параметры, у которых **нет** аналога в spdaemon: `max-dcc` (лимит соединений), `idle2` (цикл поиска отвалившихся, 10 с), `idle8`, `time_shutdown` (читается генератором, но не загрузчиком), `ignore_clean`/`tignore_clean`, `msg_duplicate_windows` (переехал в `messages.duplicate_windows`), `wwwcharset` (кодировка не добавляется), TCL-логи по дням. Cclass-классы соединений заменены `filter.rule` (но правило проверяет и текущее число онлайн-соединений с адреса, и скорость).

## 5. Что естественно в Go+WS+SQLite, а что выбрасывать

**Естественно/обязательно переносится как поведение (не как механика):**
- комнаты и broadcast — структуры hub (`map[room]map[conn]`), история — кольцевой буфер в памяти или таблица SQLite с ограничением; при перезаходах нужен буфер, как раньше.
- per-connection ping (WS ping/JSON-«keepalive»), leave-timeout по отсутствию heartbeat вместо `idle7`/PHP-cron; реконнект и «lost»-статус — на сервере.
- сессии/аутентификация — токен в первом WS-сообщении или cookie, вместо чтения `www-sess/*`; онлайн-список и права — из БД, а не из session-файла; дубликаты окон — политика «одно соединение на сессию» (сообщение о закрытии старого).
- приват, админ-сообщения по мин. access, игноры и «тотальный игнор» — фильтрация на сервере; `\x07`-маркеры скрытых полей не нужны — просто не отдавать поля в JSON.
- статистика/мониторинг (online, трафик, счётчики) — метрики/БД; heartbeat заменить healthcheck.
- IP-антифлуд/баны — middleware на HTTP/WS upgrade; баны по никам — обычные серверные баны в БД.
- shutdown/restart (graceful drain) — отдельный админ-API/сигнал.
- ботов можно оставить как признак сессии (не учитывать в online/leave).

**Выбрасывать:**
- обмен через `chat.txt` + `www-sess/*`, inotify/polling, гонки/очистку очереди, `userlist.tmp`-соседей.
- HTTP-стрим в iframe, `document.write`, `_i/_j/_p/_u`, `s()/s2()`, `z-channel.html`, `document.domain`-фикс, обход антивируса (`antivirus_hack`), `frame_irc.php`-редирект через `/cpsr460/...`.
- HTML-протокол с внедрённым JS целиком: сервер должен слать типизированные JSON-события, а XSS/smiles/linkify — делать на клиенте (сейчас это PHP `msgpost.php`).
- кросс-доменные/прокси-костыли: `X-Real-IP`-frontend, `url_path`-cron, `/cpsr460/`-путь; вместо этого слушать WS на своём origin/reverse-proxy.
- ручной `crond.php`, `runstatus.tmp`-автозапуск (`cron_run.php`), статистика в файлах.
- «всё в одном HTTP-потоке с HTML» — взаимозаменяется WS; историю лучше в SQLite, лог — в структурный лог.
- лимиты прежних браузеров/IE (`frame_irc.php` заглушка для IE) — по условию задачи не нужны.

## 6. Чек-лист функционального паритета (сервер)

- [ ] Аутентификация по сессии/токену; отказ неавторизованным; поддержка уже существующего PHP-логина (cookie/session-id) или нового токена; проверка полей `nick, access, sex, auth, skin, status, away, nickcss/nickhtml`.
- [ ] Комнаты: `main` по умолчанию, список `rooms.txt`-эквивалент, создание на лету, удаление пустой непостоянной, смена комнаты, изоляция истории/broadcast.
- [ ] Онлайн-список: вход/выход при подключении/отключении, статусы joining/joined/lost, боты, отправка полного списка новому клиенту (с правами доступа к полям).
- [ ] События входа/выхода (`_j`/`_p`-эквиваленты) с текстами по скину и полу, случайный выбор; флаг «в буфер/без буфера».
- [ ] Общие, серверные, приватные сообщения; фильтр по игнорам отправителя; админ-сообщения по порогу access; сообщения от session, отсутствующей в чате, отбрасываются.
- [ ] История на комнату: лимит N, доставка при входе до `end_of_buffer`, затем topic; очистка (`clear_history`), потеря при рестарте допустима (или хранение в SQLite).
- [ ] Приват не попадает чужим, флаг nobuf (уведомления/ping не в историю).
- [ ] Тайминги: ping/keepalive (10 с), удаление после потери связи (600 с настраиваемо), подключение-таймаут, «lost» при обрыве без немедленного удаления.
- [ ] Дубликаты соединений одной сессии: закрыть старое с уведомлением.
- [ ] Игноры пользовательские (add/remove/clear-all) и тотальный (add/remove/clear-all); админы выше порога игнорированию не подвержены; очистка при выходе/таймауте.
- [ ] Rate-limit/антифлуд подключений по IP (правила с маской, max_connections, connections per minute, блокировка на время), список заблокированных и ручное снятие (unignore).
- [ ] Права: видимость адреса/хоста/браузера/готов и usernum только с `access >= view_ip`; смена access/auth/status/away рассылается всем.
- [ ] Команды: clear_history, topic/topic_cron, loadskin (или эквивалент), shutdown, restart, join, op/deop, botreg — в новом API; проверка прав — на сервере, а не в PHP.
- [ ] Graceful restart/shutdown с уведомлением всех и закрытием соединений; очистка сессий; перечитывание конфига.
- [ ] Статистика: соединения (всего/чат/ошибки/игнор), in/out байты и сообщения, online, игноры, uptime; heartbeat/healthcheck; лог с уровнями и ротацией.
- [ ] Совместимость с внешним cron/PHP не требуется, но поведение «отвалившихся» (нет heartbeat → lost → leave) должно быть воспроизведено сервером.
- [ ] Конфигурируемые тексты (join/leave/topic/restart/duplicate/end_of_buffer) и скины — вынести в шаблоны; HTML-экранирование и запрет пользовательского JS — на сервере/клиенте, не как «готовый HTML из PHP».
- [ ] Сохранение ников/time/away/idle-статистики для админки (кто когда вошёл, сколько сообщений, последняя активность).
