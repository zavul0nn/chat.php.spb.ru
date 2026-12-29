# Сторонние материалы

## QIP-pidgin smileys

The QIP smiley gallery in `web/static/smiles/qip/` is the **QIP-pidgin**
smiley theme from the Debian source package `gaim-themes` 0.2-3, built as
`pidgin-themes_0.2-3_all.deb`.

- Package: https://packages.debian.org/sid/all/pidgin-themes
- Source: https://sources.debian.org/src/gaim-themes/0.2-3/
- Theme author (from the original `theme` file): Miha_v014aR@_8)
- Copyright and license notices: `web/static/smiles/qip/COPYRIGHT`
- License: GNU General Public License, version 2 or later (`GPL-2.0+`).
  A copy of the license text is in `web/static/smiles/qip/LICENSE`.
- Detailed provenance: `web/static/smiles/qip/SOURCE.md`

## Original chat modules

The main-page chat feed is adapted from the module «Вывод сообщений на
Главную страницу» for the original chat. The music section is informed by the
module «Музыка для чата» (`mod_music_kng_ver2.1`), implemented anew in Go,
WebSocket and HTML5 without the original PHP/ActiveX code. Both modules were
written by Sergey Sergeevich Pechkarev (Sergey_KNG):

- Website: http://www.kenigs.info
- Contact from the original modules: admin@kenigs.info
- Original module archives: `chatmod/` in the development workspace

The original modules ask that their authorship and the kenigs.info attribution
be retained.

## Legacy chat modules

Several modules from the user-prepared legacy archive (`modules/`) were
adapted to the Go/HTML5 implementation:

- «Шрифты и цвета KNG» — Сергей Печкарёв (Sergey_KNG), kenigs.info. The
  original palette values are retained in `internal/domain/user_settings.go`.
- «Панель форматирования» — author not identified in the archive; formatting
  tags and the layout-conversion button were reimplemented.
- «Праздничный день» — автор указан в исходных данных модуля как RooT;
  календарь праздников адаптирован, авторские шуточные записи исключены.
- «Фото в анкету 4.2» — Оскорбин Сергей Александрович (Хранитель),
  sergey@buryatia.net / chatmod.net.ru, GNU GPL. Фото, голоса, комментарии
  и галерея перереализованы на Go/SQLite.
- «Кто смотрел анкету» — Tomshin Artem (TwEaKeR), CHAT.PHP.SPB.RU, 2006.
  Исходный код распространять запрещено; поведение и хранение просмотров
  перереализованы самостоятельно, PHP-код модуля не копировался.
- «Графические ники» — Оскорбин Сергей Александрович (Хранитель),
  sergey@buryatia.net / chatmod.net.ru, GNU GPL. Загрузка и вывод картинок
  перереализованы; небезопасные HTML-ники не переносились.
- «Эффекты» 1.0 beta 1 — автор в архиве не указан; градиентные эффекты
  перереализованы через CSS без старой MySQL-таблицы.
- «Меню ника» — Tomshin Artem (TwEaKeR), CHAT.PHP.SPB.RU / WesTweB, 2006–2007.
  Контекстное меню и действия перереализованы; пользовательский редактор
  быстрых фраз не копировался.
- «Сервисы чата» — Tomshin Artem (TwEaKeR), CHAT.PHP.SPB.RU, 2006; исходный
  код распространять запрещено. Диалог сервисов и хранение настроек
  перереализованы самостоятельно, PHP-код и файлы модуля не копировались.
- «Рейтинги пользователей» — источник top.php, автор в архиве не указан
  (ссылка chat-vkontakte.ru); рейтинги перереализованы на существующей
  статистике.
- «Личная статистика» — источник modchat.info/forum, автор не указан;
  страница перереализована на `internal/stats`.
- «Новости 2.2» — Артем Сергеевич (Fatal_error); хранение в настройках,
  санитизация HTML и страницы реализованы заново без файла `inc/news.inc`.
- «Личные смайлы» — автор в архиве не указан; галерея и хранение
  перереализованы без `src/mysmile.dat`.
- «Дополнительные команды» — NEO Артур (по установочному файлу модуля);
  перенесена только безопасная часть текстов, остальные команды не
  копировались.
- «Правила чата» — Печкарёв Сергей Сергеевич (Sergey_KNG), kenigs.info,
  версия 1.4; страница и редактирование перереализованы.
- «ЗАГС 2.0» — Корнилин Евгений Владимирович, moderntehnologic@mail.ru,
  chat-love.org.ru; виртуальный брак перереализован на `marriages` без
  таблицы `wed` и без файлов `wed_swid.php`/`heart.gif`.
- «Кляп» — Оскорбин Сергей Александрович (Хранитель), 2004–2005, GPL;
  ограничение реализовано через `user_mutes` и команды `/lock`/`/unlock`.
- «Публичный банлист» — автор в архиве не указан; страница перереализована
  на существующем `ListActiveBans` с сокращённым набором полей.
- «Невидимка» — автор в архиве не указан; режим реализован как настройка
  пользователя с правом `invisible`, без старого специального значения
  `my_status`.
- «PrivateViewer 2.0» — Оскорбин Сергей Александрович (Хранитель), 2004–2005,
  GPL; просмотр реализован заново как временный режим с отдельным правом и
  админ-логом, без файла `private_viewer.php`.
