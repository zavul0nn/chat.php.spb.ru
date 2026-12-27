# 03. Админские функции legacy-чата (chat.php.spb.ru, 2003)

Инвентаризация по `D:\deepseek\chat-php-spb-ru-04\www\`: `admin.php`, `cmd.php`, `cmd_op.php`,
`cmd_opfunc.php`, `src/msgpost.php`, `login.php`, `src/update_admcmd.php`, `src/chat-config.txt`,
`src/cnfvar.php`, `src/form_chat-config.txt`, `cron*.php`, `crond.php`, `whois.php`,
`src/br_info.php`, `src/export_*.php`, `smile.php`, `__dima.php`, `__other.php`, `__main.php`,
`help.php` (case 4/6/11/12), `admin_loginform.php`.

Код: `$s[1]` — в чате, `$s[2]` — авторизован, `$s[3]` — уровень, `$s['authnick']` — логин.
Права — `$admcmd['...']` (порог из `$conf['_admcmd']`, дефолты в `src/update_admcmd.php`);
проверка везде `$s[3] >= порог`. Владелец — `$admfirst` из `__dima.php`: всегда 1000,
не удаляется и не блокируется.

## 1. Уровни доступа и матрица прав

- **Три числа у каждого админа** (`$conf['_admlist']`, `$conf['_adminfo']`): `access` (0..1000, 0 — не админ), `edit` (до какого `access` может создавать/править/удалять других админов), `susp` (до какого `access` может блокировать). Плюс `dead`, `deadby/deadtime`, `time`, `by`, `info` (комментарий).
- Блокировку снимает только 1000; владельца нельзя тронуть; нельзя править/удалять админов с `access` ≥ своему (кроме 1000); нельзя банить/кикать админов с уровнем ≥ своему; `banlevel` при постановке обрезается до своего, снять бан можно только с `banlevel` ≤ своему; админ с `dead=1` не проходит логин.
- `admin_list`/`rights_admin` показывают, кого админ может править/блокировать; `skin/def/admin_list_help.html` — справка. Право `admin` (100) даёт только вход в admin.php и главную; всё остальное — отдельные права.

| Порог | Права |
|---|---|
| 0 | `nct`, `tct` — цвет своего ника/текста (всем) |
| 10 | `msgmaxsmile` (без лимита смайлов/URL), `/deop` |
| 50 | `ncf` — фон ника |
| 100 | `nf`, `nw`; `admin`, `adminview`; `userlist`, `/who`, `/pingall`, `viewpingall`, `alertmsg` (/big), `/ignore`, `/unignore`, `/clear`, `noidlekick` |
| 200 | `/topic`; `ip` (IP/host, [B]); `viewaddban`, `viewkick`, `viewuserban`, `viewadminban`, `banlist` |
| 300 | `addban`, `delban`, `unignore` (host-игнор), `userbase`, `usergood`, `my_status`; `/op` — 310 |
| 400 | `tf`, `tw` — шрифт/жирность сообщений |
| 500 | `limitadm`, `antiban`, `ignore`, `system_lrestart`, `system_userlist` |
| 600 | `ns`, `ts` — размер шрифта |
| 800 | `system_restart`, `system_run`, `system_die`, `system_loadskin`, `delstat`, `tcf`, `bignick`, `bigtext` |
| 900 | `/htmltopic`, `admin_chat`, `admin_list`, `useredit`, `usersetup`, `userdelete`, `usernewpass`, `fileutil`, `crash`; `/sop` — 910 |
| 1000 | `admin_html` (HTML/JS/CSS/TXT шаблоны скинов) |
| 1001 | `admin_htmlphp`, `sess`, `userviewpass` — недостижимы при макс. уровне 1000 (отключено намеренно) |

- `antiban` — вход сквозь бан; `limitadm` — вход при полном лимите; `ignore` — писать юзеру, поставившему личный игнор; `noidlekick` — не кикать за простой; `crash` — JS-прикол при бане.
- `/op` выдаёт **временный** уровень 300 (`tempadmin` снимается при выходе; `/deop` — снять).
- Права стиля (`nf..tcf`, `bignick`, `bigtext`, `my_status`) применяются и к своим настройкам (поля формы юзера скрываются, если уровня не хватает).

## 2. Админ-команды из чата

Отдельных `/ban` и `/kick` **нет**: бан/кик — только через веб (кнопка `[B]` в «Кто в чате»/`/who` → `cmd_op.php?c=banwindow` → `c=addban`). Кик — часть бана (один ник или все под маской).

| Команда | Право | Действие |
|---|---|---|
| `/me`, `.ме/.ми` | все | действие от третьего лица |
| `/away [текст]` | все (если `awaysize>0`) | AWAY-статус |
| `/w`, `/who` | `/who` (100) | список: ник, уровень; IP/host — с `ip` (200); сессия — с `sess` (1001) |
| `/p`, `/ping` | все | замер задержки |
| `/pa`, `/pingall` | `/pingall` (100) | пинг всем, лог, уведомление `viewpingall` |
| `/topic`, `/t` | `/topic` (200) | топик с тегами из `topictag`; с `/htmltopic` (900) — любой HTML/JS |
| `/big` | `alertmsg` (100) | сообщение крупным шрифтом |
| `/sop ники` | `/sop` (910) | временный админ 900 |
| `/op ники` | `/op` (310) | временный админ 300 |
| `/deop ники` | `/deop` (10) | снять доступ у себя/более низкого |
| `/ignore ник` | `/ignore` (100) | тотальный игнор (нельзя админа выше порога `ignore`), пишется в `tignore` |
| `/unignore ник\|*` | `/unignore` (100) | снять тотальный игнор |
| `/clear` | `/clear` (100) | очистить буфер сообщений с перезагрузкой окон |
| `/help`, `/помощь`, `/quit`, `/exit`, `/part` | все | справка, выход |
| `/textflood`, `/joinflood`, `/scrollflood` | 1000 | стресс-тесты — легаси |

**Бан (cmd_op.php / cmd_opfunc.php)**:
- `banwindow` (300 `addban`): браузер, IP, ссылки whois/traceroute; чекбоксы «кикать только ника», «послать JS с приколом» (право `crash`), время 1..999 + ед. сек/мин/час/ день, причина (до 500 симв. или готовый вариант), `banlevel` 0..max, конструктор маски.
- **Маска из 5 полей**: `NICK,ACCESS,USERNUM,BROWSER,HOST/IP`. `*` — любая строка, `?` — один символ, `|` — ИЛИ внутри поля; поля объединяются по И. `ACCESS`: `-1` — без логина, `0` — юзер, `100` — админ 100 и т.д. Бан по host действует и на IP (и наоборот). Лимиты: ник ≤500, host ≤1000, символы проверяет `checkbanmask()`. Маска — ключ банлиста.
- `addban` (300): пишет бан, кикает, удаляет сессию, `ADDBAN` в admin.log и уведомление `viewaddban`, плюс статистика `ban/dban/mban`. Старый бан с `banlevel` выше — перезаписать нельзя. `banlist` (200) — маска, уровень, остаток/всего, автор, причина, кикнутые; `unban` (300) — снять (`banlevel` ≤ своего), лог `DELBAN`; `addban_quick` (300) — бан по хосту на 5 ч, `banlevel=30`.
- **Автобаны** детекторов (мат/flood/caps/repeat/chars, `server_ban_me()`): маска `*,*,*,*,<host>`, `banlevel=10`, кик только автора, лог `AutoBan`. Там же `eject_cd` (выдвижение CD-ROM, VBScript) — легаси.
- `clear_history` (100) — очистка буфера (отдельного «сброса истории» в admin.php нет).
- Всё пишется в `admin.log` (`putlog2`/`putlogadmin`): ник, уровень, host, время.

## 3. Админ-панель (admin.php) и соседние страницы

Вход: `$s[2]` и `authnick` + уровень ≥ `admin` (100); `mainsecure()/checkref()`, `antihack`-токены у форм.

- **Главная**: ссылки по правам — войти в чат, «Кто в чате», BanList, история входов/банов (`login.php?c=joins`, 200), расширенная статистика, настройки (основной конфиг, доп. конфиги, админы, уровни прав, HTML-шаблоны, шаблон рег. формы), команды, состояние сервера (runstatus, список игнорируемых хостов + снятие), статистика (`stats.tmp` + график `traffic.tmp`). Просмотрщика логов в UI нет (ссылка закомментирована).
- **Основной конфиг** `c=chat` (900): форма по `src/form_chat-config.txt` (типы, проверки, описания, дефолты) → `chat-config.txt`. При смене топика — `topicsave`, при смене `tignore` — пересборка тотального игнора онлайн-юзеров; лог «Изменение настроек». Ключи `_*` и числовые не редактируются.
- **Доп. конфиги** `c=cnfvar&var=msg|rep|caps|chars|chars2|event` — просмотр с 300, сохранить может только владелец (1000): правила детектора флуда/мата, повторы, капс, повторы символов, спецэффекты/звуки; добавление/удаление правил и сброс на дефолт — владелец.
- **Администраторы** `c=admin_list` (100): список (ник, анкета, `access`, `edit`, `susp`, кем/когда, комментарий, «заблокирован»), последние просмотры. По `admin_list` (900): `add_admin` (опц. создать нового пользователя — по `newreg`), `edit_admin`, `delete_admin`, `suspend_admin` (по `susp`), `unsuspend_admin` (только 1000). `rights_admin` (100) — справка о правах/целях.
- **Уровни прав** `c=admin_level` — править пороги `$admcmd` и сбросить на дефолт; POST только для владельца.
- **Шаблоны** `c=html` (1000): файлы скина `html/js/css/txt/php` + картинки (без правки); редактор (`htmledit/htmleditpost`), `.php` — только с `admin_htmlphp` (1001, отключено); md5-токен ссылки; описание файла — строка `#$$`. (Скины — отдельные каталоги, выбор `editskin`.)
- **Управление сервером**: `run` (800; нужно `$system_run`, `$system_manual_run`, shell `$system_cmdrun`), `die` (800; уведомить всех, shutdown), `restart` (800), `lrestart` (500; сброс соединений), `deluserlist` (500; очистка юзерлиста), `miscrestart` (500), `loadskin` (800; перечитать фразы скинов), `delstat` (800; обнулить `statistic.tmp`), `update_nicklist` (900; пересборка `nicks.txt` из `daemon/db2`), `unignore host` (300). Запреты/кнопки — статические `$system_*` в `__dima.php`; блокировка автозапуска — чекбокс `autorun_block` в основном конфиге.
- **Пользователи** — через `login.php` (страница команд), кнопки `adminlinks()`: `c=info` (анкета; скрытые поля — `userbase` 300; IP/ID/реферер — `ip` 200; лист ников — `userlist` 100), `c=useredit` (900), `c=userpass` (900), `c=userdelete` (900), `c=setup` (900; стиль/скин/статус/`good`/игноры; поля фильтруются порогами `nf..tcf`, `my_status`, `usersetup`), `c=event` (звуки/эффекты), `c=view_good` (300; режимы join/talk/talkpriv/view). Равных/выше — нельзя (кроме 1000).
- **Из чата**: кнопки Banlist / Admins / ClearBuf; `[B]` в юзерлисте; `[изменить]` у топика (с `admin_chat`).
- **admin_loginform.php** (1000, только localhost): редактор формы регистрации (phpLoginForm, `src/form_loginform.php`).
- **Смайлы**: отдельной страницы в админке нет. Галереи — каталоги `im/sm*` с `_smile_conf.php` (name, title, access, adminshow/usershow 1..6, cache, url); права по порогу `access` настраиваются только правкой файла на диске. Список смайлов — из файлов.
- **Новости/рассылки**: отдельного модуля нет; роль новостей — топик и системные уведомления, «рассылка» — `/big` и сообщения `m_all`/`cmsg_allnotice` (например, при рестарте). Письма — только `mail()` в `cron_run.php`.
- **Состояние/метрики**: `stats.tmp` (старт, сокеты, игноры, версия Tcl, uptime, host, счётчики connect/out/in/line), `traffic.tmp` (8 счётчиков × 5-мин. слоты за 24 ч), `runstatus.tmp` (живость, порог `$system_timeout=120`), PID `dimachat.pid`, `ignorelist.tmp`. Для юзеров в `info[11]`: `reg_time/reg_ip`, `last_join/last_ip`, `last_usernum/last_brcode/last_br`, `last_referer`, персональная статистика.

## 4. Настройки чата

**Статические (`__dima.php`, из админки не правятся)**: `$admfirst` (владелец), `$rand_password/$cookie_pass` (подпись кук), `$wwwhost/$wwp`, `$skinlist` (скин → мин. уровень), `$msg_num=50`, `$ignore_size=20`, `$ignore_time=10` дней, `$tirc1=40/$tirc2=70/$tircdie=120`, `$tframedie=210`, `$system_run=1`, `$system_autorun=0`, `$system_manual_run/die/restart=1`, `$system_timeout=120`, `$cron_autorun=300`, `$system_cmdrun`, `$system_automail_*`, `$export=0`; `$secure` — профили high/main/low/off (quick, nick, ip, ipnet, ipcookie, br, screen, zone, computer, protect, httppass, httplost), `$mysessname/$mysesstime`, `$phpjscookie`, `$usehttppass`, `$myprotect1/2`, `$cookie_name`.

**Динамические (`chat-config.txt`; дефолты файла в репозитории)**:
- *Регистрация/вход*: `newreg=0` (0 всем…5 только 1000), `join=0`, `talk=0`, `talkpriv=0`, `view=0` (0..4), `guestnick="Гость"`, `showguestlogin=1`, `translit_def=0`, `translit_user=1`, `badnick` (список запрещённых ников), `badnick_ban=60` мин, `matnick_adm=10`, `matnick_ban=3600`, `nickmaxsym=3`, `nickmaxbc=4`, `nickmaxrepeat=3`, `nick1char=1`.
- *Доступ/лимиты*: `limit=200` (0 — без лимита, −1 — никого), `idlekick=0` мин (кик неактивных, кроме `noidlekick`), права `limitadm/antiban/ignore`.
- *Флуд/мат*: `_msg` — 3 набора правил (окна 10/30/120 с; пороги по объёму текста, числу фраз, смайлам, мату; бан, повторный бан, множитель, максимум), `adm=10`, `notice=1`, `show=0`; `_rep` (10 фраз / 300 с / 3 повтора; баны 15/120/600 c; `adm=10`); `_caps` (min 25, len 40, proc1 70, proc2 50, ban 10, pow 2, max 7200, adm 10), `_chars` (10 подряд, ban 15, pow 2, max 600, adm 1), `_chars2` (min 20, proc 70, ...); `eject_cd=0` (легаси); `_event` (f1=260, f2=90, mn=50; 12 групп: m1/m2/pm1/pm2/join/ntc для авторизованных и гостей — звук, цвет, всплытие, история).
- *Сообщения*: `msgmaxtext=1000`, `msgmaxhtml=1300`, `msgmaxsmile=4` (с правом `msgmaxsmile` — без лимита), `msgmaxurl=3`, `parsesmile=1`, `parseurl=1`, `scrollspeed=5`, `putlastnick=1`, `awaysize=50`, `away_time=15`, `away_show=1`, `status` (50 статусов), `timeshow=1`, `timetype=0` (0/1/2), `timezone=0`.
- *Топик*: `topic`, `topic_time=90` мин (0 — не показывать), `topic_old=1` (0/1/2 — кому показывать старый), `topic_index=0`, `topictag` (белый список HTML).
- *Внешность*: `title`, `meta_charset` (windows-1251 — новому стеку не нужен), `eventsgo=1`.
- *Статистика*: `statgo=1`, `statgo2=1`, `statgo3=1`, `stat_days=30`, `stat_months=24`, `st_days=15`, `st_months=24`, `stat_joins=50`, `stat_joinsban=50`.
- *Служебное*: `adminmail`, `cron=10` с, `cron_ban=15` с, `autorun_block=0`, `tignore` (список ников; сервер дописывает сам).
- Пороги прав (`_admcmd`) — страница уровней прав; `usergood`/`good` (0/1/2/3) в базе есть, но модерация анкет — опциональный плагин `src/regmod.php` (отключён).

## 5. Статистика и whois

- **Собирается** (`statistic.tmp`, `src/update_stat.php`, `msg.php`, `chatgo.php`): общий срез `create/join/peak/peaktime/cnt/cntpriv/size/ban/reg`; по дням `stat_days` и месяцам `stat_months` — `djoin/dcnt/dsize/dban/dreg/dpeak/dp5` и `m*` (dp5/mp5 — 5-минутные интервалы присутствия = человеко-часы); последние `stat_joins` входов (ник, время, уровень, host, usernum, brcode, комп-ID, причина); `stat_joinsban` — отказы из-за бана.
- **Персональная** (`statgo3`, `st_days`, `st_months`, `info[11]['st']`): входы, фразы, приватные, размер, время в чате по 5-мин. слотам, по дням/месяцам.
- **Где показывается**: главная (`login.php`), `c=stats` (дни/месяцы), `c=joins` (IP-поля — с `ip`, таблица отказов — с `viewadminban`), `c=info`, admin.php (small_stats + `traffic.tmp`).
- **Трафик-демон** (Tcl): `traffic.tmp` — 5-мин. слоты × 8 счётчиков (connect, connect_chat, connect_err, connect_ignore, out, in, line_out, line_in); `stats.tmp` — агрегаты, uptime, сокеты, игноры, версия, Tcl, PID. В Go — собственные метрики.
- **Whois**: `whois.php` — не свой сервис, а редирект/форма на внешние сервисы 2003 (RIPE, all-nettools, traceroute-шлюзы). `src/br_info.php` — отпечаток IE (экран, цветность, TZ, ActiveX CLSID, даты файлов) — легаси; ссылки видны в окне бана.

## 6. Cron и фоновые задачи

- `cron.php` (порог `cron=10` c; из `cmd.php`, `frame_kbdnull/list/irc`, `index.php`, `n.php`, `crond.php`): нет файла сессии → кик «Lost connection» через `tircdie`; нет активности дольше `tframedie` → «Ping timeout»; чистка осиротевших сессий старше 300 с; лог `www-cron.log`.
- `cron_ban.php` (`cron_ban=15` c; `chatgo.php`, просмотр банлиста, `crond.php`) — удаление истёкших банов.
- `cron_idle.php` (из `frame_list.php`/`crond.php`, при `idlekick>0`, раз в 60 с) — кик по `idlekick*60` (кроме `noidlekick`).
- `cron_run.php` (из `index.php`, `frame_list/irc`, `chat.php`; раз в `cron_autorun=300` c): автозапуск сервера через shell, если `$system_autorun=1` и `autorun_block=0`; иначе письмо админу (раз в 3 ч, `$system_automail_*`).
- `crond.php` — точка входа «все кроны» (в коде ниоткуда не подключается — предполагался системный cron/шедулер).
- **В новом стеке**: presence/heartbeat и таймауты — в Go; истечение банов и idle-kick — внутренние тикеры (или ленивая проверка при логине/действии); автостарт и письма — супервизор (systemd/k8s), не веб-процесс; файлы сессий не нужны (БД + TTL); логи — структурированные.

## 7. Внешние интеграции и экспорт

- `$export=1` (`src/export_universal.php`): внешняя MySQL-таблица пользователей любого форума — маппинг полей, `check_extern_pass` (md5 и т.п.), редиректы на регистрацию/смену пароля/удаление, служебные данные чата в колонке `info11`. `$export=2` (`src/export_postnuke.php`): вход через сессию портала PostNuke, скрытие форм, проверка личных сообщений. Новому стеку не нужны: авторизация своя, старые данные не переносим.
- `admin_loginform.php` / `src/form_*.php` — генератор и редактор HTML-форм (phpLoginForm); `form_chat-config.php`, `form_setup.php` — только с localhost. Полезны лишь как источник дефолтов и подсказок.
- `$plugrun/$plinc` — простые плагины (`foto`, `regmod`), точки `admin_moderlinks`, `userinfo_links`, `userinfo_more`. Опционально.
- whois/traceroute-ссылки на внешние 2003-сервисы — легаси (можно заменить на RDAP); `_dima_timestat.php` — dev-профайлер, не админ-функция.

## 8. Чек-лист новой админки

**Обязательно**
1. Модель: пользователь; админ-доступ (`access`, `edit`, `susp`, `blocked`, комментарий, кем/когда); права-пороги (дефолты §1); владелец (bootstrap из конфига/env) — неуязвим.
2. Вход по нику/паролю + сессия; серверная проверка прав на каждое действие; CSRF-токены (вместо `antihack`); 2FA для админов — желательное новшество.
3. Матрица прав (§1); редактирование порогов только владельцем + сброс; список админов (`access/edit/susp`/блокировка); запрет правки равных и выше (кроме 1000); ceilings `edit`/`susp`; аудит.
4. Модерация онлайн: список (ник, уровень, IP/host по `ip`, аккаунт, длительность), `[B]` → бан, банлист, снятие; кик; маска (ник, доступ, аккаунт, хост/IP) — **без** браузерного кода/номера куки; `banlevel`, время, причина, автор, остаток; автобаны.
5. Команды: `/who`, `/pingall`, `/topic` (+ HTML-топик), `/big`, `/op`, `/sop`, `/deop`, `/ignore`, `/unignore` (включая `*`), `/clear`, `/me`, `/away`, `/quit`, `/ping`, `/help`; временность админ-прав; режимные сообщения.
6. CRM: поиск, анкета, редактирование, смена пароля, удаление, персональные настройки (скин, стиль, статус, игноры, `good`), ограничения по уровню цели.
7. Настройки: типизированные формы с валидацией и описаниями, группы §4.2; правила детекторов; топик/новости; статусы; запрещённые ники; лимиты; режимы join/talk/talkpriv/view; окна статистики.
8. Уведомления staff: новые баны, попытки входа сквозь бан/из-под бана, действия с админами, недоступность сервера; аудит-лог с фильтрами (кто/что/когда/IP).
9. Статистика: онлайн/пик/входы/фразы/размер/приват/баны/регистрации; дни/месяцы; персональная; история входов и отказов; retention.
10. Фоновые задачи Go: heartbeat/presence, ping-timeout, idle-kick, истечение банов, агрегация статистики; health/status сервера (uptime, соединения, игноры, версия).
11. Бэкап/экспорт настроек (вместо сериализованных файлов); подтверждения и отдельные права на опасные операции; галереи смайлов (если сохраняем) — через админку, а не правкой `_smile_conf.php`.

**Опционально**: модерация анкет (`good`), фотомодерация, плагинные хуки, RDAP-ссылка,
публичные `c=stats`/`c=joins` с уровнями видимости.

**Осознанно выбросить**
- IE-легаси: фреймы, ActiveX (`br_plugin`), bgsound, `cool_crash`, право `crash`, отпечатки браузера/экрана/таймзоны/дат файлов (`src/br_info.php`), идентификация по `usernum` (вечная кука) и `brcode` (ID браузера), `eject_cd`/VBScript, легаси-скролл `scrollspeed`.
- `/textflood`, `/joinflood`, `/scrollflood` — стресс-тесты.
- Shell-управление из веба (`system_run/die/restart/lrestart/deluserlist/miscrestart/loadskin/update_nicklist`), автостарт и `autorun_block` (→ супервизор + health); `$system_autolock` вообще не используется.
- Правка HTML/JS/PHP-шаблонов и фраз скинов из веба (включая `admin_htmlphp`/1001), генератор форм (`admin_loginform.php`, `form_*.php`): шаблоны — в коде/теме с версионированием, PHP через веб не редактируем.
- MySQL-экспорт и PostNuke (`export_*`, `$export`), внешние whois/traceroute 2003, `_dima_timestat.php`.
- `meta_charset` (единый UTF-8), сериализованные `*-config.txt`/`*.tmp`, индекс `nicks.txt` и `update_nicklist` (БД), куки-подписи `$rand_password/$cookie_pass`, запасная IE-сессия, `$phpjscookie`.
- Файловые логи `php.log`, `flood.log`, `sess_secure.log`, `www-cron.log` как источник истины; `admin.log` → таблица `audit_log` с чтением в UI.

**Приёмка**: все пороги §1 ведут себя как описано; владелец неуязвим; маски и приоритеты
банов; временность `/op`; запрет правки равных/выше; IP только с правом `ip`; уведомления
staff; бан и idle-kick истекают без внешнего cron; статистика переживает рестарт.
