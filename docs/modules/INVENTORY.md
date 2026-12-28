# Каталог legacy-модулей

Источник: `D:\deepseek\chat-php-spb-ru-04\modules`  
Модулей: **22**, файлов: **140**.

Файл сгенерирован `tools/module_inventory.py`. Это индекс для отбора
модулей, а не инструкция по установке: старые версии PHP/MySQL и
фреймовый интерфейс требуют отдельной адаптации под Go-чат.

## Сводка

| № | Модуль | Файлов | PHP/JS/HTML | MySQL | Админка | GPL |
|---|---|---:|---:|---|---|---|
| 01 | Фото в анкету 4.2 | 15 | 4/0/11 | да | да | да |
| 05 | Кто смотрел анкету | 9 | 3/0/0 | да | — | — |
| 06 | Графические ники | 7 | 3/1/3 | да | да | да |
| 08 | Градиентные эффекты | 9 | 2/2/4 | да | да | — |
| 10 | Шрифты и цвета KNG | 3 | 1/0/0 | — | да | — |
| 11 | Личные смайлы | 3 | 1/0/0 | — | — | — |
| 24 | Дополнительные команды | 4 | 1/0/0 | — | — | — |
| 26 | Меню ника | 9 | 4/0/1 | да | — | — |
| 27 | Панель форматирования | 5 | 0/0/0 | — | — | — |
| 38 | Праздничный день | 3 | 1/0/0 | — | — | — |
| 39 | ЗАГС 2.0 | 8 | 4/0/0 | да | — | — |
| 44 | Рейтинги пользователей | 3 | 1/0/0 | — | — | — |
| 45 | Личная статистика | 4 | 1/0/1 | — | — | — |
| 47 | Новости 2.2 | 7 | 4/1/0 | — | да | — |
| 51 | Правила чата | 3 | 1/0/0 | — | — | — |
| 53 | Список ников | 3 | 1/0/0 | — | да | — |
| 54 | Сервисы чата | 26 | 7/0/1 | — | да | — |
| 58 | Кляп | 7 | 2/0/4 | — | — | да |
| 59 | Расширенный бан | 5 | 0/0/0 | — | — | — |
| 60 | Публичный банлист | 2 | 1/0/0 | — | — | — |
| 61 | Невидимка | 2 | 0/0/0 | — | да | — |
| 62 | PrivateViewer 2.0 | 3 | 1/0/1 | — | — | да |

## Карточки

### 01. Фото в анкету 4.2

- Файлов: **15**, объём: **69.4 КБ**.
- Состав: PHP `4`, JS `0`, HTML `11`, картинок `0`.
- Признаки: MySQL да, админка да, skin/HTML да, лицензия GPL.
- Документы: readme.html.
- Таблицы БД: chat_modfoto, chat_modfoto_comm, chat_modfoto_vote.
- Точки входа/файлы: html/foto_add_comments.html, html/foto_add_msg.html, html/foto_comment.html, html/foto_info_body.html, html/foto_info_end.html, html/foto_info_head.html, html/foto_info_main.html, html/foto_info_separation.html, html/foto_show.html, html/fotog_head.html, php/foto.php, php/foto_conf.php.
- Упоминания движка: `access`×5, `admin`×20, `chat_core`×6, `frame_more`×1, `mysql`×107, `skin`×3.
- Документ `readme.html`: Документация к модулю "Фото в анкету" Документация к модулю "Фото в анкету", 4.2.1 beta (12.05.2006) Скрипт создал: Оскорбин Сергей Александрович (Хранитель) e-mail: sergey@buryatia.net http://chatmod.net.ru/ 2004-2005 год. 1. Лицензия на использование Распрастраняется на основании GNU GENERAL PUBLIC LICENSE http://www.gnu.org/licenses/gpl.html 2. Состав Модуля Пакет данного ПО содержит следующие файлы: PHP Файлы: fotogal.php foto.php foto_functions.php foto_conf.php HTML шаблоны foto_add_commen
- Контакты: mail: sergey@buryatia.net; url: http://chatmod.net.ru/, http://www.gnu.org/licenses/gpl.html.

### 05. Кто смотрел анкету

- Файлов: **9**, объём: **24.3 КБ**.
- Состав: PHP `3`, JS `0`, HTML `0`, картинок `0`.
- Признаки: MySQL да, админка —, skin/HTML —, лицензия не указана.
- Документы: 42_view_useranket_/help.txt, 42_view_useranket_/Readme.txt, 55___/help.txt, 55___/Readme.txt, view_anket/Readme.txt.
- Таблицы БД: ankets_allv, ankets_view.
- Точки входа/файлы: 42_view_useranket_/view_useranket.php, 42_view_useranket_/view_useranket_twek/.htaccess, 55___/classes/class.mysql.php, view_anket/classes/class.mysql.php.
- Упоминания движка: `chat_core`×7, `mysql`×52.
- Документ `55___/Readme.txt`: # ======================================================================= # (C) 2006 - Томшин Артём (TwEaKeR) # CHAT.PHP.SPB.RU view_useranket_2_Beta_2 # thetwek@gmail.com # icq: 447149 # ======================================================================= # ======================================================================= # Распространения данного (строго) скрипта запрещено !!! Кроме (TwEaKeR) # ======================================================================= Установка 1 В __oth
- Документ `view_anket/Readme.txt`: Установка 1 В __other.php после кода: if (@intval($info[11]['reg_time'])>1) { $xtitle="Регистрация"; $xbody=date("d.m.Y H:i:s",$info[11]['reg_time'])." (". duration(time()-$info[11]['reg_time'])." назад) ". ($s[3]>=$admcmd['ip']?" Host=".@$info[11]['reg_ip']:""); $xmain.=xparse("",$xtd,get_defined_vars()); } Добавить код и настроить данные БД Mysql: include_once('classes/class.mysql.php'); $db = new mysql_db(); $dbhost='localhost'; // сервер БД $dbname='dbname'; // Имя базы данных $dbuser='dblog
- Контакты: mail: thetwek@gmail.com; url: http://php-spb.3dn.ru.

### 06. Графические ники

- Файлов: **7**, объём: **44.5 КБ**.
- Состав: PHP `3`, JS `1`, HTML `3`, картинок `0`.
- Признаки: MySQL да, админка да, skin/HTML да, лицензия GPL.
- Документы: 3) anim_nicks_4_0 Beta/readme.html.
- Таблицы БД: if.
- Точки входа/файлы: 3) anim_nicks_4_0 Beta/chat_irc_main.js, 3) anim_nicks_4_0 Beta/img_as_nick.php, 3) anim_nicks_4_0 Beta/img_as_nick_add.html, 3) anim_nicks_4_0 Beta/img_as_nick_add_admin.html, 3) anim_nicks_4_0 Beta/img_as_nick_conf.php, 3) anim_nicks_4_0 Beta/img_as_nick_inc.php, 3) anim_nicks_4_0 Beta/readme.html.
- Упоминания движка: `access`×6, `admin`×14, `chat_core`×7, `chat_js`×5, `globals`×1, `mysql`×36, `skin`×1.
- Документ `3) anim_nicks_4_0 Beta/readme.html`: Документация к модулю "Графические ники", Скрипт создал: Оскорбин Сергей Александрович (Хранитель) e-mail: sergey@buryatia.net http://chatmod.net.ru/ ICQ: 1866666 2004-2005 год. 1. Лицензия на использование Распрастраняется на основании GNU GENERAL PUBLIC LICENSE http://www.gnu.org/licenses/gpl.html 2. Состав Модуля Пакет данного ПО содержит следующие файлы: img_as_nick.php img_as_nick_conf.php img_as_nick_inc.php img_as_nick_add.html img_as_nick_add_admin.html chat_irc_main.js данный файл img_a
- Контакты: mail: sergey@buryatia.net; url: http://chatmod.net.ru/, http://chatmod.net.ru/forum/, http://www.gnu.org/licenses/gpl.html.

### 08. Градиентные эффекты

- Файлов: **9**, объём: **102.6 КБ**.
- Состав: PHP `2`, JS `2`, HTML `4`, картинок `0`.
- Признаки: MySQL да, админка да, skin/HTML да, лицензия не указана.
- Документы: gd_e_v1.0b1/help.txt, gd_e_v1.0b1/readme.htm.
- Таблицы БД: gd_e_stat.
- Точки входа/файлы: gd_e_v1.0b1/readme.htm, gd_e_v1.0b1/www/classes/class.mysql.php, gd_e_v1.0b1/www/gd_e.php, gd_e_v1.0b1/www/gd_e/api.js, gd_e_v1.0b1/www/gd_e/gd_e.js, gd_e_v1.0b1/www/skin/frame_list_iam.html, gd_e_v1.0b1/www/skin/frame_list_nick(BigChat).html, gd_e_v1.0b1/www/skin/frame_list_nick.html.
- Упоминания движка: `access`×3, `admin`×11, `chat_core`×4, `chat_js`×2, `cmd`×1, `frame_list`×3, `mysql`×69.
- Документ `gd_e_v1.0b1/readme.htm`: Инструкция Модуль: эффекты, версия 1.0 BETA 1 1) Выполнить sql-запрос: CREATE TABLE `gd_e_stat` ( `user` varchar(25) NOT NULL default '', `gard_stat1` text NOT NULL, `gard_stat2` text NOT NULL, `gard_stat3` text NOT NULL, `gard_msg` text NOT NULL, `kursiv` int(2) NOT NULL default '0', `zirniy` int(2) NOT NULL default '0', `podchercnutiy` int(2) NOT NULL default '0', `do_img` text NOT NULL, `posl_img` text NOT NULL, `graf_stat` text NOT NULL, `vkl` int(2) NOT NULL default '1', `list_color1` text 
- Контакты: url: http://$wwwhost/gd_e/upload/status/$gradnick-, http://$wwwhost/gd_e/upload/status/$load_base-, http://$wwwhost/gd_e/upload/status/$load_vkl_base_on-.

### 10. Шрифты и цвета KNG

- Файлов: **3**, объём: **6.0 КБ**.
- Состав: PHP `1`, JS `0`, HTML `0`, картинок `0`.
- Признаки: MySQL —, админка да, skin/HTML —, лицензия не указана.
- Документы: new_01_kng/help.txt, new_01_kng/README.txt.
- Таблицы БД: —.
- Точки входа/файлы: new_01_kng/__skin0.php.
- Упоминания движка: `admin`×1, `chat_core`×1, `globals`×16.
- Документ `new_01_kng/README.txt`: #### Автор модуля: Печкарёв Сергей Сергеевич or Sergey_KNG #### #### Название модуля: --- #### #### E-mail: admin@kenigs.info #### #### ICQ: 5345571 #### #### Home pages: http://www.kenigs.info #### #### Версия скрипта: --- #### #### --------------------------------------------------------------------- #### Установка: 1) Распаковываем архив. 2) Заходим в директорию, где лежат файлы __dima.php, admin.php и тд. 3) Удаляем файл __skin0.php . 4) Вставляем новый __skin0.php . #### Всё установка завер
- Контакты: mail: admin@kenigs.info; url: http://php-spb.3dn.ru, http://www.kenigs.info.

### 11. Личные смайлы

- Файлов: **3**, объём: **10.7 КБ**.
- Состав: PHP `1`, JS `0`, HTML `0`, картинок `0`.
- Признаки: MySQL —, админка —, skin/HTML да, лицензия не указана.
- Документы: help.txt, Readme.txt.
- Таблицы БД: —.
- Точки входа/файлы: mysmile.php.
- Упоминания движка: `access`×2, `chat_core`×1, `frame_more`×2, `skin`×1.
- Документ `Readme.txt`: Закачать mysmile.php на сервер, Для личных смайлов добавить в skin/def/frame_more.html Личная галерея
- Контакты: url: http://php-spb.3dn.ru, http://php.spb.ru/chat/smile.html.

### 24. Дополнительные команды

- Файлов: **4**, объём: **8.6 КБ**.
- Состав: PHP `1`, JS `0`, HTML `0`, картинок `0`.
- Признаки: MySQL —, админка —, skin/HTML —, лицензия не указана.
- Документы: команды/help.txt, команды/tegi.txt, команды/Установка.txt.
- Таблицы БД: —.
- Точки входа/файлы: команды/komands.php.
- Упоминания движка: `access`×15, `chat_core`×1.
- Документ `команды/Установка.txt`: \\\ NEO Артур //// Файл "Команды чата" к модулю "ТЭГИ" модуль тэги переделан, оставлены только команды пользователей. Установка: Скопируйте или перенесите полученный файл komands.php в директорию чата в папку WWW, где лежат файлы _dima.php, __main.php, и т.д., Добавьте ссылку типа: http://адрес_вашего_чата/komands.php в удобное для вас место... можно и чуток иначе) Установка на этом закончена)) ~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~ Если вы не смогли установить этот файл о
- Документ `команды/tegi.txt`: case "/bye": if ($s[3] И С Ч Е З А Е Т "; cmsg_all($s['nick'],"$html",0); myexit(); break; case "/мороженное": if ($s[3] каждому отмороженному по мороженному ... "; cmsg_all($s['nick'],"$html",0); myexit(); break; case "/мысля": if ($s[3] моя мысля убежалa, хлопнув дверью, аж штукатурка посыпалась... "; cmsg_all($s['nick'],"$html",0); myexit(); break; case "/вены": if ($s[3] Лучше Вскрыть на <выреЗАНО цензурОЙ> ВеНЫ чем дАждатьСЯ преЗЕМЛЕНЬЯ "; cmsg_all($s['nick'],"$html",0); myexit(); break; ca
- Контакты: mail: neo-online@mail.ru; url: http://php-spb.3dn.ru, http://адрес_вашего_чата/komands.php.

### 26. Меню ника

- Файлов: **9**, объём: **83.8 КБ**.
- Состав: PHP `4`, JS `0`, HTML `1`, картинок `0`.
- Признаки: MySQL да, админка —, skin/HTML да, лицензия не указана.
- Документы: MySQL/help.txt, MySQL/readme.txt, Без MySQL/js_menu_v0.0.4b2(no_mysql)/help.txt.
- Таблицы БД: js_menu.
- Точки входа/файлы: MySQL/classes/class.mysql.php, MySQL/js_menu.php, Без MySQL/js_menu_v0.0.4b2(no_mysql)/www/js_menu.php, Без MySQL/js_menu_v0.0.4b2(no_mysql)/www/mymenu.php, Без MySQL/js_menu_v0.0.4b2(no_mysql)/www/z-channel.html.
- Упоминания движка: `chat_core`×3, `cmd`×7, `msgpost`×1, `mysql`×30, `z_channel`×1.
- Документ `MySQL/readme.txt`: // js_menu v 00.3 1. залить папку classes и файл js_menu.php в директорию с чатом в js_menu.php настротиь переменные БД MYSQL: $dbhost $dbname $dbuser $dbpass 2. В cmd.php добавить блок и настротить переменные БД MYSQL: $dbhost $dbname $dbuser $dbpass case "menu": if(!$s[authnick]) exit("Вы должны быть зарегистрированны в чате, чтобы использовать дополнительное меню!"); include(skn("__skin1.php")); include_once("classes/class.mysql.php"); $db = new mysql_db(); $dbhost = "localhost"; $dbname = "б
- Контакты: mail: thetwek@gmail.com, tweaker3@mail.ru; url: http://php-spb.3dn.ru.

### 27. Панель форматирования

- Файлов: **5**, объём: **5.2 КБ**.
- Состав: PHP `0`, JS `0`, HTML `0`, картинок `4`.
- Признаки: MySQL —, админка —, skin/HTML да, лицензия не указана.
- Документы: kbd/readme!!!.txt.
- Таблицы БД: —.
- Точки входа/файлы: —.
- Упоминания движка: `chat_js`×1, `frame_kbd`×2, `skin`×1.
- Документ `kbd/readme!!!.txt`: Кнопочки в frame_kbd 1. Открываем Chat_kbd.js и в конце его вставляем: function msgdecode(){ var strTable1="qwertyuiop[]asdfghjklzxcvbnm,.QWERTYUIOP{}ASDFGHJKL:ZXCVBNM<>~йцукенгшщзхъфывапролдячсмитьбюЙЦУКЕНГШЩЗХЪФЫВАПРОЛДЖЯЧСМИТЬБЮЁ'\";эЭж"; var strTable2="йцукенгшщзхъфывапролдячсмитьбюЙЦУКЕНГШЩЗХЪФЫВАПРОЛДЖЯЧСМИТЬБЮЁqwertyuiop[]asdfghjklzxcvbnm,.QWERTYUIOP{}ASDFGHJKL:ZXCVBNM<>~эЭж'\";"; var strRet = ""; var Src = document.getElementById('msgname'); var strSrc = Src.value; var cTmp, nTmp; for (v

### 38. Праздничный день

- Файлов: **3**, объём: **8.9 КБ**.
- Состав: PHP `1`, JS `0`, HTML `0`, картинок `0`.
- Признаки: MySQL —, админка —, skin/HTML —, лицензия не указана.
- Документы: help.txt, Празничный день/readme.txt.
- Таблицы БД: —.
- Точки входа/файлы: Празничный день/sup_day.php.
- Упоминания движка: `chat_core`×1.
- Документ `Празничный день/readme.txt`: Праздничный день!!! О модуле!!! Данный модуль включает многие известные праздники РФ и выводит их в Топик!!!! Установка: В файле chat.php после: $x=str_replace("{@xtime}","\"+time+\"",$x); вставте: include("sup_day.php"); $x=str_replace("{@day}",$day,$x); В topic_chat.html в папке со скинов вставте {@day};
- Контакты: url: http://php-spb.3dn.ru.

### 39. ЗАГС 2.0

- Файлов: **8**, объём: **55.6 КБ**.
- Состав: PHP `4`, JS `0`, HTML `0`, картинок `2`.
- Признаки: MySQL да, админка —, skin/HTML —, лицензия не указана.
- Документы: help.txt, wed/wed/Readme.txt.
- Таблицы БД: wed.
- Точки входа/файлы: wed/wed/wed.php, wed/wed/wed_adm.php, wed/wed/wed_conf.php, wed/wed/wed_swid.php.
- Упоминания движка: `chat_core`×12, `cmd`×2, `mysql`×44.
- Документ `wed/wed/Readme.txt`: ################Модуль Загс 2.0(+MySQL) для чата chat.php.spb.ru (Д. Бородина)#### ################Данный модуль написан Корнилиным Евгением Владимировичем########## ################mail: moderntehnologic@mail.ru#################################### ################icq: 1731073###################################################### ################url: http://chat-love.org.ru/##################################### ################################################################################## ##
- Контакты: mail: moderntehnologic@mail.ru; url: http://chat-love.org.ru/#####################################, http://php-spb.3dn.ru, http://php.spb.rui/chat/license.txt..

### 44. Рейтинги пользователей

- Файлов: **3**, объём: **7.5 КБ**.
- Состав: PHP `1`, JS `0`, HTML `0`, картинок `0`.
- Признаки: MySQL —, админка —, skin/HTML —, лицензия не указана.
- Документы: help.txt, реадми.txt.
- Таблицы БД: —.
- Точки входа/файлы: top.php.
- Упоминания движка: `chat_core`×4.
- Документ `реадми.txt`: Установка модуля. ~~~~~~~~~~~~~~~~ 1. Модуль польностью автоматизирван и работает независимо от чата. Вам необ- ходимо просто перепесать файл TOP.PHP в папку chat/www/ (где находнятся файлы __dima.php, chat.php и другие). 2. Установите ссылку в чате, ссылка выглядит примерно так: Рейтинг
- Контакты: mail: support@chat-vkontakte.ru; url: http://php-spb.3dn.ru.

### 45. Личная статистика

- Файлов: **4**, объём: **5.0 КБ**.
- Состав: PHP `1`, JS `0`, HTML `1`, картинок `0`.
- Признаки: MySQL —, админка —, skin/HTML да, лицензия не указана.
- Документы: help.txt, readme.txt.
- Таблицы БД: —.
- Точки входа/файлы: youstat.html, youstsat.php.
- Упоминания движка: `access`×2, `chat_core`×2, `frame_more`×2.
- Документ `readme.txt`: # ============================= # BY http://modchat.info/forum/ # ============================= Установка: 1. Залить youstat.php в директорию чата. 2. Залить youstat.html в директорию вашего дефолтного скина. 3. Во frame_more.html добавть ссылку на мод: Статистика 4. Юзать :)
- Контакты: url: http://modchat.info/forum/, http://php-spb.3dn.ru.

### 47. Новости 2.2

- Файлов: **7**, объём: **8.4 КБ**.
- Состав: PHP `4`, JS `1`, HTML `0`, картинок `0`.
- Признаки: MySQL —, админка да, skin/HTML —, лицензия не указана.
- Документы: help.txt, Модуль Новости Version 2.2/readme.txt.
- Таблицы БД: —.
- Точки входа/файлы: Модуль Новости Version 2.2/chat_frames.js, Модуль Новости Version 2.2/inc/bottom.php, Модуль Новости Version 2.2/inc/news.inc, Модуль Новости Version 2.2/inc/news_conf.php, Модуль Новости Version 2.2/news.php.
- Упоминания движка: `admin`×4, `chat_core`×1, `frame_head`×3, `frame_kbd`×2, `frame_list`×1, `frame_more`×1.
- Документ `Модуль Новости Version 2.2/readme.txt`: _\\|//_ (` 0-0 ') -----------------------------.oooO-(_)-Oooo.---------------------------- Разработчик программного обеспечения: Артем Сергеевич (Fatal_error ®) Электронная почта: dj-fatalik@inbox.ru Вы можете отблагодарить автора за его труд чисто символической суммой (кто сколько захочет): ++++WEB MONEY ПЕРЕВОДЫ++++ E711186917270 Евро R454637056608 Рубли Z507900923037 Доллары Скрипт представляет собой Вывод новостей в окно чата , а точнее в файл frame_head.html. Вывод новостей как просто, так 
- Контакты: mail: dj-fatalik@inbox.ru; url: http://Lovekazan.com, http://lovekazan.com, http://php-spb.3dn.ru.

### 51. Правила чата

- Файлов: **3**, объём: **10.9 КБ**.
- Состав: PHP `1`, JS `0`, HTML `0`, картинок `0`.
- Признаки: MySQL —, админка —, skin/HTML —, лицензия не указана.
- Документы: Новая папка (2)/help.txt, Новая папка (2)/README.txt.
- Таблицы БД: —.
- Точки входа/файлы: Новая папка (2)/p1.php.
- Упоминания движка: `access`×3, `chat_core`×4, `cmd`×1.
- Документ `Новая папка (2)/README.txt`: #### Автор модуля: Печкарёв Сергей Сергеевич or Sergey_KNG #### #### Название модуля: Модуль для чата chat.php.spb.ru "Правила чата" #### #### E-mail: admin@kenigs.info #### #### ICQ: 5345571 #### #### Home pages: http://www.kenigs.info #### #### Версия скрипта: 1.4 #### #### Если вы порядочный человек (а не вор), то использовать #### #### этот программный продукт, полученный абсолютно бесплатно, #### #### вы обязаны в соответствии с лицензией. Лицензия этого модуля #### #### запрещает удалять у
- Контакты: mail: admin@kenigs.info; url: http://chat2.kenigs.info/p1.php?kng=main\, http://php-spb.3dn.ru, http://www.kenigs.info.

### 53. Список ников

- Файлов: **3**, объём: **2.8 КБ**.
- Состав: PHP `1`, JS `0`, HTML `0`, картинок `0`.
- Признаки: MySQL —, админка да, skin/HTML —, лицензия не указана.
- Документы: help.txt, прочти меня.txt.
- Таблицы БД: —.
- Точки входа/файлы: test.php.
- Упоминания движка: `admin`×1, `chat_core`×2.
- Документ `прочти меня.txt`: Список всех ников в чате! 1)закиньте файл test.php в папку www вашего чата!!! 2)создайте ссылку в admin.php(там саме найдёте где создать)
- Контакты: url: http://php-spb.3dn.ru, http://www.poligon-soft.nnov.ru.

### 54. Сервисы чата

- Файлов: **26**, объём: **127.7 КБ**.
- Состав: PHP `7`, JS `0`, HTML `1`, картинок `14`.
- Признаки: MySQL —, админка да, skin/HTML да, лицензия не указана.
- Документы: help.txt, Модуль сервисы/Readme.txt.
- Таблицы БД: —.
- Точки входа/файлы: Модуль сервисы/services.php, Модуль сервисы/sours/.htaccess, Модуль сервисы/sours/adm1.inc, Модуль сервисы/sours/adm2.inc, Модуль сервисы/sours/adm3.inc, Модуль сервисы/sours/all.inc, Модуль сервисы/sours/serv.html, Модуль сервисы/sours/serv.inc, Модуль сервисы/sours/vlad.inc.
- Упоминания движка: `access`×9, `admin`×2, `chat_core`×5.
- Документ `Модуль сервисы/Readme.txt`: # ======================================================================= # (C) 2006 - Томшин Артём (TwEaKeR) # CHAT.PHP.SPB.RU Services_v1.1 # thetwek@gmail.com # http://westweb.net.ru # ======================================================================= # ======================================================================= # Распространения данного (строго) скрипта запрещено !!! # ======================================================================= # =================================
- Контакты: mail: thetwek@gmail.com; url: http://$wwwhost/services.php, http://php-spb.3dn.ru, http://westweb.net.ru.

### 58. Кляп

- Файлов: **7**, объём: **11.0 КБ**.
- Состав: PHP `2`, JS `0`, HTML `4`, картинок `0`.
- Признаки: MySQL —, админка —, skin/HTML да, лицензия GPL.
- Документы: a4) Clyap/help.txt, a4) Clyap/readme.html.
- Таблицы БД: —.
- Точки входа/файлы: a4) Clyap/clyap_add.html, a4) Clyap/clyap_del.html, a4) Clyap/clyap_lock.html, a4) Clyap/mod_clyap.php, a4) Clyap/mod_clyap_conf.php, a4) Clyap/readme.html.
- Упоминания движка: `access`×2, `globals`×3, `msgpost`×1, `skin`×1.
- Документ `a4) Clyap/readme.html`: Документация к модулю "Кляп", Документация к модулю Clyap 1.0 Скрипт создал: Оскорбин Сергей Александрович (Хранитель) e-mail: sergey@buryatia.net http://chatmod.net.ru/ ICQ: 1866666 2004-2005 год. 1. Лицензия на использование Распрастраняется на основании GNU GENERAL PUBLIC LICENSE http://www.gnu.org/licenses/gpl.html 2. Состав Модуля Пакет данного ПО содержит следующие файлы: PHP Файлы: mod_clyap.php mod_clyap_conf.php HTML шаблоны clyap_add.html clyap_lock.html clyap_del.html Данный файл 3. У
- Контакты: mail: sergey@buryatia.net; url: http://chatmod.net.ru/, http://php-spb.3dn.ru, http://www.gnu.org/licenses/gpl.html.

### 59. Расширенный бан

- Файлов: **5**, объём: **11.6 КБ**.
- Состав: PHP `0`, JS `0`, HTML `0`, картинок `0`.
- Признаки: MySQL —, админка —, skin/HTML да, лицензия не указана.
- Документы: БАН модули/help.txt, БАН модули/Кляпы/1)_Стандарт.txt, БАН модули/Кляпы/2)_Доработать.txt, БАН модули/Окно_при_входе_сквозь_бан/BAN_Версия 1.1.txt.
- Таблицы БД: —.
- Точки входа/файлы: —.
- Упоминания движка: `access`×4, `frame_more`×1, `globals`×3, `msgpost`×1, `skin`×2.
- Документ `БАН модули/Окно_при_входе_сквозь_бан/BAN_Версия 1.1.txt`: // Модуль "Бан" для чата php.spb.ru // Версия: 1.1 // (C) 2006 - Андрей (Maus) // maus@mygomel.com // http://chat.mygomel.com/ // ICQ 307065 ** **** Открываем файл chatgo.php, затем ищем строчку ** $mymask1=mymask(1); ** **** После неё вставляем: ** // ----------- Вывод инфы о банах ---- © 2005 Maus ---------------------- include_once("cmd_opfunc.php"); preg_match("/([^,]+),([^,]+),([^,]+),([^,]+),([^,]+)/si", $mymask1, $maus); preg_match("/([^,]+),([^,]+),([^,]+),([^,]+),([^,]+)/si", $mymask0, 
- Документ `БАН модули/Кляпы/1)_Стандарт.txt`: 3.2. Добавте следующий код (выделенный черним) в msgpost.php case "/ignore": if ($s[3] $GLOBALS['admcmd']['/ignore']) exitnotice("Can't ignored chat admins. User ".html($ni)." have level {$user[$ni]['admin']}."); m_add_totalignore($ni); cmsg_admin(10,"New total ignore for ".html($ni)." (command by ".html($s['nick']).")"); loaduser(1); $user[$ni]['tignore']=1; saveuser(); $ni=sl($ni); trim(sl($conf['tignore'])); if (strpos($conf['tignore'],$ni)===false) { loadconf(1); $conf['tignore'].=" $ni"; sa
- Контакты: mail: maus@mygomel.com; url: http://chat.mygomel.com/, http://php-spb.3dn.ru.

### 60. Публичный банлист

- Файлов: **2**, объём: **1.8 КБ**.
- Состав: PHP `1`, JS `0`, HTML `0`, картинок `0`.
- Признаки: MySQL —, админка —, skin/HTML —, лицензия не указана.
- Документы: BAN/Реадми.txt.
- Таблицы БД: —.
- Точки входа/файлы: BAN/banuser.php.
- Упоминания движка: `chat_core`×2.
- Документ `BAN/Реадми.txt`: Если вы хотите показывать банлист всем юзерам не только админам. Засунте файл BAN.php в каталог www и cделайте ссылку http://ваш чат/BANuser.php эээ...короч реадми было пустое но вроде делал SLIM
- Контакты: url: http://ваш.

### 61. Невидимка

- Файлов: **2**, объём: **5.6 КБ**.
- Состав: PHP `0`, JS `0`, HTML `0`, картинок `0`.
- Признаки: MySQL —, админка да, skin/HTML —, лицензия не указана.
- Документы: help.txt, невидимка).txt.
- Таблицы БД: —.
- Точки входа/файлы: —.
- Упоминания движка: `access`×1, `admin`×2, `chat_core`×3, `chat_js`×4, `cmd`×2.
- Документ `невидимка).txt`: > > v1.0 > > > > > > Введение: > > _______________________ > > > > Невидимость это особый СТАТУС администратора, при котором его ник, отображается только возле > > отправленного им сообщения. Это статус, а значит, что при смене статуса администратор перестаёт > > быть невидимым. Для того чтобы у вас появился статус невидимости слдеует Для редактирования нужны следующие файлы: chatgo.php, chat.php, chat.js, chat_irc_main.js, admin.php, > > cmd.php, index.php (все перечисленные файлы находятся в о
- Контакты: url: http://php-spb.3dn.ru.

### 62. PrivateViewer 2.0

- Файлов: **3**, объём: **4.8 КБ**.
- Состав: PHP `1`, JS `0`, HTML `1`, картинок `0`.
- Признаки: MySQL —, админка —, skin/HTML да, лицензия GPL.
- Документы: 8) PrivateViewer/help.txt, 8) PrivateViewer/readme.html.
- Таблицы БД: —.
- Точки входа/файлы: 8) PrivateViewer/private_viewer.php, 8) PrivateViewer/readme.html.
- Упоминания движка: `access`×3, `chat_core`×5, `globals`×2, `msgpost`×2.
- Документ `8) PrivateViewer/readme.html`: Документация к модулю "Чтение приватов", PrivateViewer Документация к модулю PrivateViever Версия модуля: 2.0 Release Скрипт создал: Оскорбин Сергей Александрович (Хранитель) e-mail: sergey@buryatia.net http://chatmod.net.ru/ ICQ: 1866666 2004-2005 год. 1. Лицензия на использование Распрастраняется на основании GNU GENERAL PUBLIC LICENSE http://www.gnu.org/licenses/gpl.html 2. Состав Модуля Пакет данного ПО содержит следующие файлы: readme.html private_viever.php 3. Установка 1. Перепишите файл 
- Контакты: mail: sergey@buryatia.net; url: http://chatmod.net.ru/, http://php-spb.3dn.ru, http://www.gnu.org/licenses/gpl.html.

