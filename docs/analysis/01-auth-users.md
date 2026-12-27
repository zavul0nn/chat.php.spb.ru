# 01. Авторизация, регистрация, профиль, безопасность

> Legacy chat.php.spb.ru (PHP4, 2003; исходники уже в UTF-8). Инвентаризация по `login.php`, `chatgo.php`, `chat.php`, `src/login_form*.php`, `src/form_*.txt`, `src/session_step*.php`, `src/secure_*.php`, `src/set_cookie_myprotect.php`, `src/br_info.php`, `src/export_*.php`, `src/update_*.php`, `__dima.php`, `__main.php`, `__other.php`, `help.php`. Данные не мигрируем. Значения по умолчанию — из `__dima.php`, `src/chat-config.txt` и `src/form_chat-config.txt`; конфиг конкретного чата может отличаться от дефолтов формы.

## 1. Сценарии входа

**1.1 Гость.** На главной (`skin/def/index_.html`) при `$conf['showguestlogin']=1` есть кнопки «Я новенький» и «Гостевой вход». Обе ведут POST-ом в `chatgo.php` (`what=join|guest|novic`, `antihack=joinchat`). `novic` показывает только памятку. `what=guest` присваивает `$mynick = $conf['guestnick'].sprintf('%04d', mt_rand(0,9999))` (по умолчанию `Гость1234`), если текущий ник в сессии ещё не начинается с `guestnick`; пароль пустой, `s[2]=0`, профиль не создаётся. Далее те же проверки входа (ник, бан, мат, лимит, похожие ники).

**1.2 Регистрация.** `login.php?c=reg` (POST на себя). Допуск по `$conf['newreg']`: 0 — всем, 1 — запрещена, 2 — только авторизованным, 3/4/5 — только админам +100/+900/+1000. Запрещена при `s[1]` (в чате); при `$export` редирект на `$export_url_reg`. Форма — `src/form_loginform.txt` (phpLoginForm). Валидация: общие проверки loginform + `check_reg_nick()` (`src/misc.php`); сложность пароля и подтверждение e-mail не проверяются. После успеха `dbsave()`, `s[2]=1`, `s[3]=0`, `authnick=$form['nick']`, self-POST в `c=reg_ok` со скрытым `form[pass]`; ссылка «Войти в чат» получает `crypt_pass=urlencode(encrypt($form['pass'], $cookie_pass))`. E-mail не подтверждается, капчи/троттлинга/проверки бана нет, статус модерации `good=0`.

**1.3 Обычный вход.**
- В чат: POST `chatgo.php` (`mynick`, `pass`, `mysecure`, `savepass`, `what`, `js=1`, `antihack`). Ник — trim, пробелы→`_`, до 100 символов; проверка ника, бана, мата, лимита. Зарегистрированный ник без пароля не пускается; пароль проверяется `checkpass()`: внутренняя база — `sl($pass)==sl($info['pass'])`, т.е. **регистронезависимо**, пароль хранится открытым текстом. Незарегистрированный ник с пустым паролем пускается только при `$conf['join']=0`. При успехе: `s[2]=1`, `s['authnick']=sl($nick)`, `info[11]` копируется в `s[11]`, затем `secure_reset()`; админ-уровень берётся из `$admlist[$authnick]`, если `$adminfo[$authnick]['dead']==0`.
- «Вход без входа в чат»: `login.php?c=login` → POST `c=slogin` (только `nick`, `pass`; `checkref`). Даёт ту же авторизацию для просмотра/правки профиля, настроек и админки; при `s[1]` запрещён.
- Вход под другим ником снимает авторизацию (`s[2]=0`, `s[3]=0`, `authnick=''`). При коллизии с зарегистрированным ником похожий онлайн-ник выкидывается, даже если он был гостем.
- Сообщения об ошибках различают «пользователь не зарегистрирован» и «неверный пароль»; ограничения попыток нет.

**1.4 Автовход и «запомнить меня».** Настоящего токена автовхода нет.
- Сессия хранит `s[2]=1`; пока она жива (в `help.php` указано ~30 мин после последнего обращения), вход в чат без пароля разрешён при `quick=1`; в `high` — требуется пароль.
- `$mysessname="CPSRSID"`, `$mysesstime=60` — запасная cookie с session_id на 60 с после закрытия браузера (обход багов IE). `$phpjscookie=1` дополнительно ставит cookie через JS. Session_id также принимается из параметра/Referer/Basic-пользователя/`MYSESSID` (см. §3).
- `savepass` пишет cookie `CPSR` со значениями `nick, pass, textcol, un, skin, se`, зашифрованными обратимым `encrypt()` с секретом `$cookie_pass` (по умолчанию `1234567`, автогенерируется `modify_dima_php()` при первом запуске), срок 777 дней. Пароль можно расшифровать, зная секрет сервера. На главной в поле пароля подставляется строка `get from cookie`, которую `chatgo.php` заменяет на пароль из cookie.
- `savepass` не запрещён в `high`, хотя `help.php` и описание режима обещают обратное; «Временное сохранение пароля» в справке реализовано через `quick`+живую сессию.
- Хуки `plugrun('autologin')` вызываются, но плагина автовхода в поставке нет.

**1.5 Выход.**
- `login.php?c=logout&antihack=…`: при нахождении в чате `quituser()`, очищается cookie `CPSR`, `cleanident()`/`cleanident2()` обнуляют `s[1..3]`, `authnick`, ник, историю сообщений; PHP-сессия не уничтожается. `gourl=0` → форма входа, `gourl=1` → главная; при `$export_url_logout` — редирект. Требуется `checkhack("logout")`.
- «Выйти из чата» (`/quit`, `/exit`, `/part`, `n.php N3`): `s[1]=0`, авторизация `s[2]` сохраняется, поэтому `quick=1` позволяет вернуться без пароля.
- `clean-ident.php`: полный сброс — очищает `CPSR`, `CPSRPR1`, `CPSRPR2`, `CPSRSID`, создаёт новый session_id и перебрасывает на URL с `session_id:pr1@host` (Basic-креды в URL). Применяется как «выйти насовсем»/смена IP.

**1.6 Восстановление пароля.** `login.php?c=forget` (форма) → `c=sforget` (`ni`, `email`), без авторизации; при `$export` — редирект на `$export_url_forget`. Проверки: ник существует, `info['mail']` совпадает с введённым e-mail (через `sl()`), `info['forget']==1`. Отправляет письмо (`html_mime_mail`) с **открытым паролем** `info['pass']`, From — `$conf['adminmail']` (дефолт-заглушка `Enter@Your_MAIL_here.ru`), пишет лог. Троттлинг попыток закомментирован; существование ника раскрывается. Токена, срока действия, инвалидации сессий нет.

**1.7 Смена пароля.** `c=userpass` → POST `c=userpass_post`; нужна авторизация. Свой пароль — с проверкой старого (`sl($pass1)!==sl($info['pass'])`); админ с `$admcmd['usernewpass']` (900) меняет без старого; владельцу `$admfirst` другой админ пароль менять не может. Новый пароль 3–100 символов, совпадает с повтором; сохраняется как `sl($pass2)` (нижний регистр!), без хеша. Защита формы — `antihack_L2`.

**1.8 Удаление аккаунта.** `c=userdelete` → `c=userdelete_post` (`antihack_L3`). Себя — любой авторизованный; чужих — только с `userdelete` (900), нельзя удалять админов равного/высшего уровня (кроме уровня 1000). `$admfirst` удалить нельзя. Удаляется `.db2` и запись в `nicks.txt`; при самоудалении — `session_destroy()`, при удалении другого — выкидывание из онлайн-листа. Мягкого удаления и подтверждения паролем нет; при `$export` — `$export_url_userdelete`.

## 2. Регистрация и профиль

**Поля анкеты (`src/form_loginform.txt`, 16 полей):** `nick` (обяз., проверяется `preg_check` 2–16), `pass` (password, 3–100, не trim), `pass2` (повтор, `save=0`), `name` (обяз., 4–100), `year` (select 1930–2000, не обяз.), `mail` (обяз., `check=mail`, `public=0`), `pubmail` (не обяз., `public=1`), `forget` (checkbox, default 1, `public=0`), `location` (2–100), `sex` (radio 0=скрывает / 1=муж / 2=жен, default 0), `icq` (5–15 цифр), `url` (URL), `eye` (≤20), `hair` (3–20), `height` (3–20), `about` (textarea ≤4096). Служебные ключи `_var/_error/_main/_form/_css`. В `useredit` поля `nick/pass/pass2` исключены: ник после регистрации не меняется. Структуру анкеты админ правит через `admin_loginform.php` (ровно уровень 1000, phpLoginForm); `src/form_setup.php` — такой же редактор настроек, но только с localhost и не пользовательская фича.

**Валидация ника.** `$preg_check` (`__dima.php`): `^[a-z0-9_~!@^().-]{2,16}$` или кириллический вариант; смешивать латиницу и кириллицу нельзя. `check_reg_nick()` дополнительно: занятость в `nicks.txt`, похожесть в онлайне и БД, запрет префикса `guestnick` (нельзя регистрировать `Гость…`), лимиты `nickmaxsym`=3, `nickmaxbc`=4, `nickmaxrepeat`=3, `nick1char`=1 (в `src/chat-config.txt`). При входе в чат: `badnick` (в приложенном `src/chat-config.txt`: `*admin* *админ* *moder* *owner* *владелец* *chat*`, бан `badnick_ban`=60 мин) и мат в нике (автобан `matnick_ban`=3600 с; админам ≥ `matnick_adm`=10 можно). При регистрации `badnick`/мат не проверяются.

**Похожие ники.** `$reg` — таблица омоглифов (`а↔a`, `о↔0/o`, `е↔e`, `с↔c`, `б↔6`, `ч↔4`, `и↔u/й`, `ю↔ю/!о`, цифры и т.п.). `onlinechecknick()` проверяет `$user`, `dbchecknick()` — весь `nicks.txt`. Похожие ники регистрировать нельзя; авторизованный пользователь при входе выкидывает любой похожий онлайн-ник («ник-коллизия»). Это эвристика эпохи cp1251/IE — в новом стеке заменить нормализацией Unicode (NFC/NFKC, casefold) и простой таблицей confusables.

**Пароль/email.** Пароль: обязателен, 3–100, `pass2` равен `pass`, сложность не проверяется; хранится открытым текстом; сравнение регистронезависимое; при смене пароль приводится к нижнему регистру. E-mail: `lfcheck_mail()` — local-part 1–20 `[a-z0-9_.-]`, домен с 2+ буквами или TLD из списка; не проверяется реально, уникальность не требуется, подтверждения нет; `mail` скрыт, `pubmail` публичен.

**Модерация `good`.** `info[11]['good']`: 0 — не модерирован, 1 — одобрен, 2 — не одобрен, 3 — заблокирован. `good=3` запрещает авторизацию (кроме админов +1); `join=2` пускает 0/1, `join=3` — только 1, `join=4` — только админов; аналогично `view/talk/talkpriv`. Меняют `usergood` (300) или `usersetup` (900). Отдельный модуль `regmod` в поставке только упомянут в `__dima.php`. В `login_info()` ветка `view=1` фактически отсутствует — ограничение просмотра анкет для неавторизованных не срабатывает.

**Баны.** При регистрации баны не проверяются. Вход в чат (`chatgo.php`) проверяет `banlistswap.tmp` (регулярка из `banlist.tmp`) по маске `$s['nick'], $s[3], usernum, brcode, host` и по IP; админы с `antiban` (500) проходят. Отказ пишется в `cstat['joinsban']`. Есть лимит `limit`=200 (обход при `limitadm`=500) и автобаны за badnick/matnick. Бан по внешней MySQL не поддерживается.

**Экспорт во внешнюю MySQL.** `$export`: 0 — выкл.; 1 — `export_universal.php` (mysql_*), 2 — `export_postnuke.php`. При включении регистрация/восстановление/смена/удаление/правка анкеты уводятся на `$export_url_*`; пароль проверяется `check_extern_pass()` (пример: `sl(md5($chatpwd))==sl($forumpwd)`). Внешняя таблица должна иметь колонку `$export_info11` (BLOB) под `serialize($info[11])`; `dbsave_ext()` пишет только её. В этом снимке `export_postnuke.php` — только инструкция, кода нет (режим 2 нерабочий). Не переносить; при необходимости — отдельный SSO/OAuth.

**Что реально фича, что легаси.** Фичи: регистрация/вход, уникальность и похожесть ников, гостевой вход, анкета/профиль, личные настройки, `good`-модерация, баны на входе, восстановление по e-mail как идея, удаление аккаунта. Легаси: phpLoginForm (serialized-формы, `login_form*.php`), файловая БД и `nicks.txt`, plaintext-пароли, шифрование пароля в cookie, пароль в письме, `$reg`-омоглифы, внешняя MySQL/PostNuke, миграторы `update_chat.php`/`update_admcmd.php`.

## 3. Режимы безопасности

`$secure` (`__dima.php`), по умолчанию `main`; пользователь выбирает `mysecure` при входе, выбор пишется в `s['se']`/cookie `CPSR`; неверное значение → `main`.

| Режим | quick | nick | ip | ipnet | ipcookie | br | screen | zone | computer | protect | httppass | httplost |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| high | 0 | 0 | 1 | 0 | 0 | 1 | 1 | 1 | 1 | 1 | 1 | 1 |
| main | 1 | 1 | 1 | 0 | 1 | 1 | 1 | 1 | 1 | 1 | 0 | 0 |
| low | 1 | 1 | 0 | 1 | 1 | 1 | 1 | 1 | 0 | 0 | 0 | 0 |
| off | 1 | 1 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |

**Что реально проверяется.**
- `br`: `User-Agent` (до 200) сверяется с `s['br']` в `mainsecure()` на каждой странице; изменение → `s['dead']=1`, блокировка сессии. Обновление браузера даёт ложное срабатывание.
- `ip`/`ipnet`: только `REMOTE_ADDR` (IPv4, без IPv6/XFF). `ip` — точное совпадение; `ipnet` — первые два октета совпадают и разница третьего <16. При смене IP: если `ipcookie` и cookie `CPSRPR1` совпала с `s['pr1']` — IP прозрачно переносится; при `httppass` аналогично по HTTPkey; иначе блок (`src/secure_ip.php`).
- `protect`: cookie `CPSRPR1` должна совпадать с `s['pr1']` (12 случайных символов, `getprotect()`); ставится на 777 дней, раз в 600 с обновляется тем же значением. `CPSRPR2` в этом снимке не выставляется.
- `httppass`: HTTP Basic (`PHP_AUTH_USER` = 32-символьный session_id, `PHP_AUTH_PW` = `pr3`), `WWW-Authenticate: Basic realm="HTTPpass"`, 401 в `session_step2_init.php` (только MSIE); `httplost` — повторный запрос 401 после проверки PR1/браузера. Ключ `pr3` и счётчик `pr3cnt` живут в сессии.
- `screen/zone/computer`: `screen.width/height/colorDepth`, `getTimezoneOffset()`, плагины/CLSID (IE) собирает `src/br_info.php`; `secure_adv.php` сверяет их при входе в чат независимо от флагов (изменение → `blocked`). `brcode` (md5-свёртка UA/плагинов/дат файлов Windows/экрана/таймзоны) пишется в юзерлист, баны, `last_brcode`, но `mainsecure()` его не сверяет. Флаги `computer`, `nick`, `screen`, `zone` в проверках не используются — мёртвая конфигурация.
- `quick`: `chatgo.php` требует пароль для уже авторизованного, если `quick=0` (только `high`). `help.php` показывает HTTPkey и для `main`, но в `$secure` `main.httppass=0` — расхождение справки и кода.

**2026: сохранить.** Серверные сессии с HttpOnly/Secure/SameSite, session_id только в cookie; ротация id при входе/смене прав; idle + absolute timeout; «запомнить меня» — отдельный rotatable-токен (selector/validator, хеш в БД); опциональная привязка к IP/AS (по умолчанию выключена, лучше лог + повторная аутентификация при резкой смене); CSRF/Origin (§6), rate limiting, MFA для админов.
**Выбросить:** fingerprint по UA/экрану/таймзоне/плагинам/CLSID, скрытые даты файлов, ComputerID/brcode; режимы `high/main/low/off` целиком; PR1-cookie, PR2/PR3-ключи, HTTP Basic/HTTPkey/httplost, CPSRSID/JS-куки, session_id в URL/Referer/Basic, автогенерацию cookie-секретов; `secure_dead/secure_adv/secure_hackdetect` как механику.

## 4. Пользовательские данные и настройки

**Хранение.** Файлы `daemon/db2/<первый hex md5(nick)>/<hex(nick)>.db2` — `serialize($info)`; индекс `nicks.txt` (список ников); ограничение `dbsave_int()` — 100 000 байт на профиль; блокировки flock. Онлайн-лист — `chatpath/userlist.tmp`; сессии — PHP. Ник ищется после `sl()`, поэтому регистр не важен. Миграция не нужна.

**Анкета (`$info`).** Поля из §2 (сохраняются с `save=1`; `pass2` нет), плюс `$info[11]`. `nick` и `pass` — особые. `login_info()` показывает только поля `public=1 && save=1`; свои — всегда; ограничения — `$conf['view']`/`good`, но см. баг с `view=1` выше. Админам +200 (`ip`) показываются host/реферер/UA/`brcode`, +300 (`userbase`) — скрытые поля, +1001 (`userviewpass`) — пароль (plaintext). В `useredit` пароль недоступен; смена — отдельно.

**`$s[11]` / `$info[11]`.** При входе копируется из профиля (`info[11]` → `s[11]`), при сохранении — обратно. Содержит:
- визиты: `reg_time`, `reg_ip`, `last_join`, `last_ip`, `last_usernum`, `last_br`, `last_brcode`, `last_referer`;
- настройки из `form_setup.txt`: `good`, `nf, nw, ns, nct, ncf, tf, tw, ts, tct, tcf` (шрифт/цвет/размер ника и текста), `mymsg_blink`, `msgforme_blink`, `my_timeshow` (0/1/2), `my_infomsg` (приветствие ≤200), `my_status` (≤200), `my_translit` (0/1/2), `skin`, `ignore_nicks`, `ignore_texts`, `ignore_fonts`, `events` (0–3);
- игноры: `ignore` (map usernum→ник), `ignorelast`; лимит `$ignore_size`=20, очистка через `$ignore_time`=10 дней;
- персональная статистика: `st` с `djoin, dcnt, dcntpriv, dsize, dp5, mjoin, mcnt, mcntpriv, msize, mp5` (дни/месяцы);
- события: `e_<etype>_snd` (URL звука), `_vol`, `_loop`, `_time`, флаги реакций `e_<etype>_<param>`; правятся на `login.php?c=event`, показ — `statgo3`/`eventsgo`.

**Cookie/сессия.** `CPSR` (ник, пароль, цвет, `un`, скин, `se`), `CPSRPR1`, `CPSRSID`, `CPSRPR2` (не выставляется), PHP-session cookie. `$phpjscookie=1` дублирует cookie через JS. `usernum` (`$fusernum`) — постоянный номер посетителя (растёт на 1), хранится в cookie `un`, участвует в игнорах/банах/статистике. Basic-креды `authuser/authpass` — для HTTPkey. `$s` содержит session_id, `s[1..3]`, `authnick`, `nick`, `se`, `savepass`, `pr1..pr3`, `pr3cnt`, `br*`, `addr/host`, `usernum`, `skin`, `nickcss`, `msg`, `ignore`, `my_status`; `$s[11]` — копия профиля.

**Статистика/аудит (auth-события).** `cstat` (`statistic.tmp`, при `statgo`): `joins` — ник, время, уровень доступа, host, usernum, флаг авторизации, brcode, referer; `joinsban` — отказы из-за бана. Доступ к истории — `viewadminban` (200). Логи: `php.log`, `admin.log`, `sess_secure.log` (безопасность сессий), `flood.log`.

**Онлайн-лист.** На ник: `[0]` session_id, время входа, `join`, `msgcount`, `say`, `live`, `auth`, `admin`, `addr`, `host`, `br`, `brcode`, `status`, `my_status`, `usernum`, `sex`, `skin`, `nickhtml`, `nickcss`, `ignore`, `tempadmin`. В новом стеке — таблица присутствия, не файл.

## 5. Роли и уровни доступа

- В сессии: `s[1]` — в чате, `s[2]` — авторизован, `s['authnick']` — sl-ник, `s[3]` — уровень админа. Админ-права активны только при `s[2]=1`, наличии `authnick` в `$admlist`, равенстве `s[3]==$admlist[authnick]` и `$adminfo[authnick]['dead']==0`; иначе `s[3]=0`. При входе под другим ником авторизация снимется.
- `$admfirst` — владелец, задаётся в `__dima.php` (в нижнем регистре, без пробелов; дефолт-заглушка невалидна). `conf2admlist()` при валидном значении добавляет его в `_admlist` с 1000 и в `_adminfo` (edit/susp=1000, dead=0, info «Владелец чата»). Старые `admlist`/`only_reg` переносятся `update_admcmd.php`/`update_chat.php`. Владельца нельзя удалить, а его пароль может менять только он сам.
- `$admlist` — map ник→уровень (0–1000+); `$adminfo[ник]` — `edit`, `susp`, `dead`, `time`, `by`, `info`. `dead=1` аннулирует админ-права (`s[3]=0` при входе и на каждой странице в `main.php`), `edit/susp` ограничивают управление админами. Временные админы `/op` (300) и `/sop` (900) живут только пока юзер в чате (`userlist[..]['tempadmin']`), не сохраняются.
- Числовые уровни — пороги `$admcmd` (`src/update_admcmd.php`): 100 — `admin`, `adminview`, `/who`, `userlist`; 200 — `ip`, `banlist`, `viewuserban`; 300 — `addban`, `delban`, `usergood`, `userbase`; 500 — `limitadm`, `antiban`, `ignore`, `system_lrestart`; 800 — `system_run/die/restart`; 900 — `admin_chat`, `admin_list`, `useredit`, `usersetup`, `userdelete`, `usernewpass`, `fileutil`; 1000 — `admin_html`; 1001 — `admin_htmlphp`, `sess`, `userviewpass`. Права на стили: `nf`100, `nct`0, `my_status`300, `ns`600, `tcf`800 и т.д.
- Обычные пользователи ролей не имеют: их ограничивают `good` (0–3) и `join/view/talk/talkpriv` (0 — все, 1 — авторизованные, 2 — не модерированные или одобренные, 3 — одобренные, 4 — админы +1). Админы +1 от `good` не зависят.
- Проверка чужого профиля: `useredit/usersetup/usernewpass/userdelete` (900); админам нельзя менять равных/высших, кроме уровня 1000; операции пишутся в `admin.log`. Доступ к `admin.php` — `s[3] >= $admcmd['admin']` (100); к редактору анкеты — ровно 1000; к просмотру пароля — 1001.
- Новый стек: явные роли (user/moderator/admin/owner) + таблица прав; не переносить числовые пороги и `$admlist` в конфиге. Сохранить защиту владельца и запрет на равных/высших; добавить 2FA, ревокацию сессий, audit-log.

## 6. Antihack / checkref / checkpost / checkpr2

- `checkpost()` — требует `REQUEST_METHOD=post`, иначе exit «HACK_DETECT». Используется в `check_operation()` (например, `event_post`).
- `checkref()` — выделяет host из `HTTP_REFERER` и требует равенства `$wwwhost`; пустой Referer или без `://` пропускается. Вызывается в `login.php`, `chatgo.php`, `chat.php`, `check_operation()`. От CSRF не защищает (Referer можно не прислать/подменить).
- `antihack($name)`/`antihackform($name)`/`checkhack($name)`: серверный токен `md5(microtime().session_id().mt_rand())` (либо `getprotect()`), хранится в `$s["antihack_$name"]`, сверяется с `antihack` из GET/POST. Имена: `joinchat` (вход в чат), `logout`, `htmledit` (правка HTML-шаблонов), `L1` (правка анкеты), `L2` (смена пароля), `L3` (удаление), `L5` (события). Токен не одноразовый и без срока; `L1/L2` пересоздаются при каждой выдаче формы, остальные переиспользуются всю сессию; привязка к действию — только по имени ключа. В формах логина/регистрации токена нет. `getantihack()` — отдельный md5 для формы.
- `checkpr2()` — сессионный ключ `pr2` (из `getprotect()`), вставляется в чат-страницы через `jscoding('pr2', …)`, клиент возвращает его в скрытом поле; `chat.php` и `n.php` сверяют. Это обфускация/анти-скрипт, а не CSRF-токен.
- Дополнительно: `globalvar()` не даёт переопределить внутренние переменные из GET/POST/COOKIE (защита от register_globals); `check_operation()` объединяет `checkref/checkpost`, проверку авторизации, antihack, ACL по `$admcmd` и лог; `remoteaddr()` берёт только `REMOTE_ADDR`.
- Замена: SameSite-cookies + проверка `Origin`/`Sec-Fetch-Site` на всех изменяющих запросах (включая WebSocket upgrade); CSRF-токен на сессию (ротация при входе, одноразовый для смены пароля/удаления/смены e-mail); изменяющие операции — только POST/PUT/DELETE. Referer — лишь дополнительный сигнал. WebSocket: аутентификация по HttpOnly-cookie при handshake + Origin allowlist, не токен в query.

## 7. Чек-лист нового стека и что осознанно выбросить

**Чек-лист.**
- [ ] `users` (id, login + normalized_login unique case-insensitive, password_hash Argon2id, email + verified_at, role, status, created_at, last_login_at, failed_logins, locked_until); `profiles` (nickname, name, year, location, sex, icq, url, about, avatar) и privacy-флаги; `user_settings` (JSON/колонки) — только актуальные настройки.
- [ ] `sessions` (id-хеш, user_id, ip, ua, created_at, last_seen_at, expires_at, revoked_at); ротация при входе/повышении прав, idle + absolute timeout, logout-all; «запомнить меня» — отдельный ротируемый токен (selector/validator, хеш, device-info), HttpOnly/Secure/SameSite.
- [ ] Регистрация: переключатель уровня `newreg`, подтверждение e-mail, rate limit + капча, уникальность/confusables ника (NFC/NFKC + casefold + таблица), пароль ≥8–12 символов + проверка утечек; без автовхода через URL/зашифрованный пароль; гостевые сессии — эфемерные записи с TTL.
- [ ] Вход: один endpoint, обезличенные ошибки, лимиты по IP и аккаунту, опциональная блокировка/backoff, повторная аутентификация для чувствительных операций, опциональная привязка к IP (выкл. по умолчанию, только лог), 2FA для админов.
- [ ] Сброс пароля: случайный токен (в БД — хеш, одноразовый, TTL 15–30 мин), инвалидация остальных сессий, rate limit, никаких открытых паролей; смена пароля — с подтверждением текущего.
- [ ] Админка: проверка прав на каждом endpoint, защита владельца, пароли недоступны для просмотра, audit-log, 2FA; баны (если нужны) — по пользователю/роли/IP с аудитом, без fingerprint.
- [ ] CSRF/Origin/SameSite, экранирование вывода, prepared SQL, CSP, отсутствие session_id в URL; WebSocket-handshake с cookie+Origin; тесты на fixation/IDOR/CSRF/rate-limit/границы админ-прав.
- [ ] Просмотр чужих профилей с учётом privacy; при необходимости перенести `good` как статус одобрения; настройки пользователя — формат времени, оформление, транслит, игноры (лимит/TTL); события/звуки — только если реально нужны, без произвольных URL.

**Осознанно выбросить.** IE-фреймы/ActiveX/bgsound/`<img>`-даты; fingerprint (UA, экран, цвет, таймзона, плагины, ComputerID, brcode); режимы `$secure` и PR1/PR2/PR3, HTTP Basic/HTTPkey/httplost; `savepass` с обратимым шифрованием пароля, `crypt_pass`; plaintext-пароли и восстановление пароля письмом; `CPSRSID`/`phpjscookie`/session_id в URL и Referer; внешнюю MySQL/PostNuke (`$export`); файловые профили, `nicks.txt`, файловый онлайн-лист; `$admfirst`/`$admlist` в конфиге и уровни 1000/1001 → RBAC; phpLoginForm (`login_form*.php`, serialized-формы); `$reg`-омоглифы → нормализация/confusables; `checkpr2`-обфускацию и Referer-проверку; плагины (`autologin`) без контракта; `myprotect2`, мёртвые флаги `nick/screen/zone/computer`.

**Сохранить по смыслу.** Разделение «выйти из чата» / «выйти из аккаунта», гостевой вход, «запомнить меня» как UX, запрет входа под занятым/чужим ником, роли владельца и админов, журналирование входов и банов, опциональная привязка сессии к IP.
