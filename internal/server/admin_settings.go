package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	"chat.php.spb/internal/domain"
	"chat.php.spb/internal/settings"
	"chat.php.spb/internal/store"
)

// Field kinds used by the admin settings form builder.
const (
	adminSettingKindText      = "text"
	adminSettingKindInt       = "int"
	adminSettingKindBool      = "bool"
	adminSettingKindLines     = "lines"
	adminSettingKindSelectInt = "select_int"
	adminSettingKindSelectStr = "select_str"

	adminMaxSeconds     = 10 * 365 * 24 * 60 * 60
	adminMaxThreshold   = 100000000
	adminMaxFloodRules  = 20
	adminMaxListEntries = 1000
)

// Sections of the general chat settings form.
const (
	adminSettingsSecGeneral  = "Общие"
	adminSettingsSecEntry    = "Регистрация, вход и ники"
	adminSettingsSecMessages = "Сообщения, оформление и топик"
	adminSettingsSecMedia    = "Фото и графические ники"
	adminSettingsSecServices = "Сервисы и команды"
	adminSettingsSecStats    = "Статистика"
)

type adminSettingOption struct {
	Value string
	Label string
}

// adminSettingsSpec describes one form field: how it is displayed and how its
// POST value is parsed. Field is the Go name of the Settings field, Name is
// the HTML form name (kept equal to the JSON tag for convenience).
type adminSettingsSpec struct {
	Section    string
	Kind       string
	Name       string
	Field      string
	Label      string
	ErrorLabel string
	Hint       string
	Min        int
	Max        int
	Required   bool
	MaxLen     int
	MaxItems   int
	MaxLine    int
	Rows       int
	Options    []adminSettingOption
}

func (spec adminSettingsSpec) errorLabel() string {
	if spec.ErrorLabel != "" {
		return spec.ErrorLabel
	}
	return spec.Label
}

// adminSettingField is the view model consumed by the generic field template.
type adminSettingField struct {
	Kind    string
	Name    string
	Label   string
	Hint    string
	Text    string
	Int     int
	Bool    bool
	Rows    int
	Min     int
	Max     int
	MaxLen  int
	Options []adminSettingOption
}

type adminSettingsSection struct {
	Title  string
	Fields []adminSettingField
}

type adminFloodRuleView struct {
	Index    int
	Window   adminSettingField
	Bytes    []adminSettingField
	Messages []adminSettingField
	Smiles   []adminSettingField
	Mat      []adminSettingField
}

type adminDetectorView struct {
	Sections  []adminSettingsSection
	Flood     []adminSettingField
	Rules     []adminFloodRuleView
	RuleCount int
}

type adminEventPrefView struct {
	Title  string
	Fields []adminSettingField
}

type adminEventView struct {
	General []adminSettingField
	Prefs   []adminEventPrefView
}

var (
	adminRegModeOptions = []adminSettingOption{
		{Value: "0", Label: "0 — разрешена всем"},
		{Value: "1", Label: "1 — регистрация запрещена"},
		{Value: "2", Label: "2 — только авторизованным"},
		{Value: "3", Label: "3 — только администраторам (100+)"},
		{Value: "4", Label: "4 — только администраторам (900+)"},
		{Value: "5", Label: "5 — только владельцу (1000)"},
	}
	adminAccessModeOptions = []adminSettingOption{
		{Value: "0", Label: "0 — все пользователи, даже неавторизованные"},
		{Value: "1", Label: "1 — только авторизованные"},
		{Value: "2", Label: "2 — не модерированные и одобренные (good 0/1)"},
		{Value: "3", Label: "3 — только одобренные (good 1)"},
		{Value: "4", Label: "4 — только администраторы"},
	}
	adminShowOptions = []adminSettingOption{
		{Value: "0", Label: "0 — показывать сообщение и банить"},
		{Value: "1", Label: "1 — скрывать сообщение и банить"},
		{Value: "2", Label: "2 — не показывать и не банить"},
	}
	adminShowTimeOptions = []adminSettingOption{
		{Value: "0", Label: "0 — не показывать время"},
		{Value: "1", Label: "1 — час:мин"},
		{Value: "2", Label: "2 — час:мин:сек"},
	}
	adminTimeTypeOptions = []adminSettingOption{
		{Value: "0", Label: "0 — серверное время с локальной зоной"},
		{Value: "1", Label: "1 — единое серверное время"},
		{Value: "2", Label: "2 — локальное время браузера (с погрешностью)"},
	}
	adminTopicOldOptions = []adminSettingOption{
		{Value: "0", Label: "0 — никому"},
		{Value: "1", Label: "1 — только администраторам (100+)"},
		{Value: "2", Label: "2 — всем посетителям"},
	}
	adminNickFirstCharOptions = []adminSettingOption{
		{Value: "0", Label: "0 — только с буквы"},
		{Value: "1", Label: "1 — с буквы или цифры"},
		{Value: "2", Label: "2 — с любого допустимого символа"},
	}
)

// adminSettingsSpecs covers every editable top-level field of Settings. Rights,
// detectors, events and Version are intentionally absent: they are managed by
// their own forms/sections and must survive a save via Clone.
var adminSettingsSpecs = []adminSettingsSpec{
	// Общие.
	{Section: adminSettingsSecGeneral, Kind: adminSettingKindText, Name: "title", Field: "Title", Label: "Название чата", Required: true, MaxLen: 200, Hint: "Показывается в заголовке окна и шапке."},
	{Section: adminSettingsSecGeneral, Kind: adminSettingKindText, Name: "admin_email", Field: "AdminEmail", Label: "E-mail администратора", MaxLen: 254, Hint: "Пусто — не показывать."},
	{Section: adminSettingsSecGeneral, Kind: adminSettingKindSelectStr, Name: "default_room", Field: "DefaultRoom", Label: "Комната по умолчанию", Required: true, Hint: "В неё попадают пользователи, если комната не выбрана."},
	{Section: adminSettingsSecGeneral, Kind: adminSettingKindSelectStr, Name: "default_theme", Field: "DefaultTheme", Label: "Тема по умолчанию", Required: true, Hint: "Сейчас реализована только тема def."},
	{Section: adminSettingsSecGeneral, Kind: adminSettingKindInt, Name: "history_size", Field: "HistorySize", Label: "История сообщений при входе", Min: 1, Max: 1000, Hint: "Сколько последних сообщений показывать."},
	{Section: adminSettingsSecGeneral, Kind: adminSettingKindInt, Name: "message_retention_days", Field: "MessageRetentionDays", Label: "Хранить сообщения, дней", Min: 0, Max: 36500, Hint: "0 — не удалять сообщения по возрасту."},
	{Section: adminSettingsSecGeneral, Kind: adminSettingKindInt, Name: "ping_interval_seconds", Field: "PingIntervalSeconds", Label: "Интервал ping, секунд", Min: 5, Max: 3600},
	{Section: adminSettingsSecGeneral, Kind: adminSettingKindInt, Name: "leave_timeout_seconds", Field: "LeaveTimeoutSeconds", Label: "Таймаут потери связи, секунд", Min: 10, Max: 86400},
	{Section: adminSettingsSecGeneral, Kind: adminSettingKindInt, Name: "max_connections_per_ip", Field: "MaxConnectionsPerIP", Label: "Максимум соединений с IP", Min: 1, Max: 100000},
	{Section: adminSettingsSecGeneral, Kind: adminSettingKindInt, Name: "connections_per_minute", Field: "ConnectionsPerMinute", Label: "Подключений в минуту с IP", Min: 1, Max: 100000},
	{Section: adminSettingsSecGeneral, Kind: adminSettingKindInt, Name: "ip_block_seconds", Field: "IPBlockSeconds", Label: "Блокировка IP, секунд", Min: 1, Max: adminMaxSeconds, Hint: "Применяется при превышении лимитов подключений."},
	{Section: adminSettingsSecGeneral, Kind: adminSettingKindInt, Name: "login_max_attempts", Field: "LoginMaxAttempts", Label: "Попыток входа", Min: 1, Max: 1000},
	{Section: adminSettingsSecGeneral, Kind: adminSettingKindInt, Name: "login_window_seconds", Field: "LoginWindowSeconds", Label: "Окно попыток входа, секунд", Min: 1, Max: adminMaxSeconds},
	{Section: adminSettingsSecGeneral, Kind: adminSettingKindInt, Name: "login_block_seconds", Field: "LoginBlockSeconds", Label: "Блокировка после попыток, секунд", Min: 0, Max: adminMaxSeconds},
	{Section: adminSettingsSecGeneral, Kind: adminSettingKindInt, Name: "password_min_length", Field: "PasswordMinLength", Label: "Минимальная длина пароля", Min: 1, Max: 128},

	// Регистрация, вход и ники.
	{Section: adminSettingsSecEntry, Kind: adminSettingKindSelectInt, Name: "new_registration_mode", Field: "NewRegistrationMode", Label: "Кто может регистрироваться", Min: 0, Max: 5, Options: adminRegModeOptions},
	{Section: adminSettingsSecEntry, Kind: adminSettingKindSelectInt, Name: "join_mode", Field: "JoinMode", Label: "Кто может входить в чат", Min: 0, Max: 4, Options: adminAccessModeOptions},
	{Section: adminSettingsSecEntry, Kind: adminSettingKindSelectInt, Name: "talk_mode", Field: "TalkMode", Label: "Кто может писать в общий чат", Min: 0, Max: 4, Options: adminAccessModeOptions},
	{Section: adminSettingsSecEntry, Kind: adminSettingKindSelectInt, Name: "talk_priv_mode", Field: "TalkPrivMode", Label: "Кто может писать в приват", Min: 0, Max: 4, Options: adminAccessModeOptions},
	{Section: adminSettingsSecEntry, Kind: adminSettingKindSelectInt, Name: "view_mode", Field: "ViewMode", Label: "Кто может смотреть анкеты", Min: 0, Max: 4, Options: adminAccessModeOptions},
	{Section: adminSettingsSecEntry, Kind: adminSettingKindBool, Name: "show_guest_login", Field: "ShowGuestLogin", Label: "Показывать гостевой вход"},
	{Section: adminSettingsSecEntry, Kind: adminSettingKindText, Name: "guest_nick", Field: "GuestNick", Label: "Префикс гостевых ников", Required: true, MaxLen: 100, Hint: "К нему добавляется случайное число; зарегистрированный ник не может с него начинаться."},
	{Section: adminSettingsSecEntry, Kind: adminSettingKindText, Name: "bad_nicks", Field: "BadNicks", Label: "Запрещённые ники (маски)", MaxLen: 20000, Hint: "Через пробел; * — любая часть. Попытка входа банит по правилам ниже."},
	{Section: adminSettingsSecEntry, Kind: adminSettingKindInt, Name: "bad_nick_ban_minutes", Field: "BadNickBanMinutes", Label: "Бан за запрещённый ник, минут", Min: 0, Max: 5256000},
	{Section: adminSettingsSecEntry, Kind: adminSettingKindInt, Name: "mat_nick_admin_level", Field: "MatNickAdminLevel", Label: "Не проверять мат в нике с уровня", Min: 0, Max: 1001, Hint: "0 — отключить проверку, 1001 — не проверять никого."},
	{Section: adminSettingsSecEntry, Kind: adminSettingKindInt, Name: "mat_nick_ban_seconds", Field: "MatNickBanSeconds", Label: "Бан за мат в нике, секунд", Min: 0, Max: adminMaxSeconds},
	{Section: adminSettingsSecEntry, Kind: adminSettingKindInt, Name: "nick_max_repeat", Field: "NickMaxRepeat", Label: "Повторов символа в нике", Min: -1, Max: 1000, Hint: "-1 или 0 — не проверять."},
	{Section: adminSettingsSecEntry, Kind: adminSettingKindInt, Name: "nick_max_symbols", Field: "NickMaxSymbols", Label: "Спецсимволов в нике", Min: -1, Max: 1000, Hint: "-1 — не проверять."},
	{Section: adminSettingsSecEntry, Kind: adminSettingKindInt, Name: "nick_max_upper", Field: "NickMaxUpper", Label: "Заглавных букв в нике", Min: -1, Max: 1000, Hint: "-1 — не проверять."},
	{Section: adminSettingsSecEntry, Kind: adminSettingKindSelectInt, Name: "nick_first_char_mode", Field: "NickFirstCharMode", Label: "Первый символ ника", Min: 0, Max: 2, Options: adminNickFirstCharOptions},
	{Section: adminSettingsSecEntry, Kind: adminSettingKindInt, Name: "online_limit", Field: "OnlineLimit", Label: "Лимит онлайн", Min: -1, Max: 1000000, Hint: "-1 — никого не пускать, 0 — без лимита."},
	{Section: adminSettingsSecEntry, Kind: adminSettingKindInt, Name: "idle_kick_minutes", Field: "IdleKickMinutes", Label: "Кик за простой, минут", Min: 0, Max: 5256000, Hint: "0 — не кикать."},
	{Section: adminSettingsSecEntry, Kind: adminSettingKindBool, Name: "translit_default", Field: "TranslitDefault", Label: "Транслит включён по умолчанию"},
	{Section: adminSettingsSecEntry, Kind: adminSettingKindBool, Name: "translit_user_allowed", Field: "TranslitUserAllowed", Label: "Разрешить пользователям переключать транслит"},
	{Section: adminSettingsSecEntry, Kind: adminSettingKindInt, Name: "ignore_max", Field: "IgnoreMax", Label: "Максимум игноров", Min: 0, Max: 100000},
	{Section: adminSettingsSecEntry, Kind: adminSettingKindInt, Name: "ignore_ttl_days", Field: "IgnoreTTLDays", Label: "Срок игнора, дней", Min: 0, Max: 36500},

	// Сообщения и оформление.
	{Section: adminSettingsSecMessages, Kind: adminSettingKindInt, Name: "msg_max_text", Field: "MsgMaxText", Label: "Максимальная длина текста", Min: 20, Max: 100000},
	{Section: adminSettingsSecMessages, Kind: adminSettingKindInt, Name: "msg_max_html", Field: "MsgMaxHTML", Label: "Максимальная длина HTML", Min: 20, Max: 1000000, Hint: "Должна быть не меньше максимальной длины текста."},
	{Section: adminSettingsSecMessages, Kind: adminSettingKindInt, Name: "msg_max_smiles", Field: "MsgMaxSmiles", Label: "Максимум смайликов в сообщении", Min: 0, Max: 100000},
	{Section: adminSettingsSecMessages, Kind: adminSettingKindInt, Name: "msg_max_urls", Field: "MsgMaxURLs", Label: "Максимум ссылок в сообщении", Min: 0, Max: 100000},
	{Section: adminSettingsSecMessages, Kind: adminSettingKindBool, Name: "parse_smiles", Field: "ParseSmiles", Label: "Разбирать смайлики"},
	{Section: adminSettingsSecMessages, Kind: adminSettingKindBool, Name: "parse_urls", Field: "ParseURLs", Label: "Разбирать ссылки"},
	{Section: adminSettingsSecMessages, Kind: adminSettingKindBool, Name: "put_last_nick", Field: "PutLastNick", Label: "Сохранять ник в поле ввода после отправки"},
	{Section: adminSettingsSecMessages, Kind: adminSettingKindBool, Name: "away_show", Field: "AwayShow", Label: "Показывать статус AWAY"},
	{Section: adminSettingsSecMessages, Kind: adminSettingKindInt, Name: "away_time_minutes", Field: "AwayTimeMinutes", Label: "Через сколько минут ставить AWAY", Min: 0, Max: 5256000},
	{Section: adminSettingsSecMessages, Kind: adminSettingKindInt, Name: "away_size", Field: "AwaySize", Label: "Максимальная длина AWAY-текста", Min: 0, Max: 100000},
	{Section: adminSettingsSecMessages, Kind: adminSettingKindSelectInt, Name: "show_time", Field: "ShowTime", Label: "Показывать время в сообщениях", Min: 0, Max: 2, Options: adminShowTimeOptions},
	{Section: adminSettingsSecMessages, Kind: adminSettingKindSelectInt, Name: "time_type", Field: "TimeType", Label: "Тип времени", Min: 0, Max: 2, Options: adminTimeTypeOptions},
	{Section: adminSettingsSecMessages, Kind: adminSettingKindInt, Name: "timezone_offset_seconds", Field: "TimezoneOffsetSecs", Label: "Сдвиг часового пояса, секунд", Min: -86400, Max: 86400, Hint: "Положительное значение увеличивает показанное время."},
	{Section: adminSettingsSecMessages, Kind: adminSettingKindLines, Name: "statuses", Field: "Statuses", Label: "Статусы", MaxItems: 500, MaxLine: 200, Rows: 8, Hint: "По одному статусу в строке."},
	{Section: adminSettingsSecMessages, Kind: adminSettingKindInt, Name: "topic_time_minutes", Field: "TopicTimeMinutes", Label: "Периодическая рассылка топика, минут", Min: 0, Max: 5256000, Hint: "0 — не рассылать; топик всё равно показывается при входе."},
	{Section: adminSettingsSecMessages, Kind: adminSettingKindSelectInt, Name: "topic_old", Field: "TopicOld", Label: "Кому показывать старый топик", Min: 0, Max: 2, Options: adminTopicOldOptions},
	{Section: adminSettingsSecMessages, Kind: adminSettingKindBool, Name: "topic_index", Field: "TopicIndex", Label: "Показывать топик на главной странице"},
	{Section: adminSettingsSecMessages, Kind: adminSettingKindBool, Name: "events_enabled", Field: "EventsEnabled", Label: "Уведомления и события включены по умолчанию"},
	{Section: adminSettingsSecMessages, Kind: adminSettingKindLines, Name: "total_ignore", Field: "TotalIgnore", Label: "Тотальный игнор (ники)", MaxItems: adminMaxListEntries, MaxLine: 200, Rows: 5, Hint: "По одному нику в строке; ники приводятся к нижнему регистру."},
	{Section: adminSettingsSecMessages, Kind: adminSettingKindLines, Name: "join_phrases_male", Field: "JoinPhrasesMale", Label: "Фразы входа (мужской род)", MaxItems: 500, MaxLine: 500, Rows: 4, Hint: "По одной фразе в строке; {@nick} — ник. Пусто — не показывать."},
	{Section: adminSettingsSecMessages, Kind: adminSettingKindLines, Name: "join_phrases_female", Field: "JoinPhrasesFemale", Label: "Фразы входа (женский род)", MaxItems: 500, MaxLine: 500, Rows: 4, Hint: "По одной фразе в строке; {@nick} — ник."},
	{Section: adminSettingsSecMessages, Kind: adminSettingKindLines, Name: "join_phrases_user", Field: "JoinPhrasesUser", Label: "Фразы входа (универсальные)", MaxItems: 500, MaxLine: 500, Rows: 4, Hint: "По одной фразе в строке; {@nick} — ник."},
	{Section: adminSettingsSecMessages, Kind: adminSettingKindLines, Name: "part_phrases_male", Field: "PartPhrasesMale", Label: "Фразы выхода (мужской род)", MaxItems: 500, MaxLine: 500, Rows: 4, Hint: "По одной фразе в строке; {@nick} — ник."},
	{Section: adminSettingsSecMessages, Kind: adminSettingKindLines, Name: "part_phrases_female", Field: "PartPhrasesFemale", Label: "Фразы выхода (женский род)", MaxItems: 500, MaxLine: 500, Rows: 4, Hint: "По одной фразе в строке; {@nick} — ник."},
	{Section: adminSettingsSecMessages, Kind: adminSettingKindLines, Name: "part_phrases_user", Field: "PartPhrasesUser", Label: "Фразы выхода (универсальные)", MaxItems: 500, MaxLine: 500, Rows: 4, Hint: "По одной фразе в строке; {@nick} — ник."},

	// Фото и графические ники.
	{Section: adminSettingsSecMedia, Kind: adminSettingKindInt, Name: "photo_max_file_mb", Field: "PhotoMaxFileMB", Label: "Максимум одного фото, МБ", Min: 1, Max: 50, Hint: "Файлы больше этого размера не загружаются."},
	{Section: adminSettingsSecMedia, Kind: adminSettingKindInt, Name: "photo_album_quota_mb", Field: "PhotoAlbumQuotaMB", Label: "Лимит альбома пользователя, МБ", Min: 1, Max: 102400, Hint: "Суммарный размер всех фото одного пользователя."},
	{Section: adminSettingsSecMedia, Kind: adminSettingKindInt, Name: "photo_max_width", Field: "PhotoMaxWidth", Label: "Максимальная ширина фото, px", Min: 100, Max: 30000},
	{Section: adminSettingsSecMedia, Kind: adminSettingKindInt, Name: "photo_max_height", Field: "PhotoMaxHeight", Label: "Максимальная высота фото, px", Min: 100, Max: 30000},
	{Section: adminSettingsSecMedia, Kind: adminSettingKindInt, Name: "photo_per_page", Field: "PhotoPerPage", Label: "Фото на странице галереи", Min: 1, Max: 200},
	{Section: adminSettingsSecMedia, Kind: adminSettingKindInt, Name: "graphic_nick_max_file_kb", Field: "GraphicNickMaxFileKB", Label: "Максимум графического ника, КБ", Min: 1, Max: 2048},
	{Section: adminSettingsSecMedia, Kind: adminSettingKindInt, Name: "graphic_nick_max_width", Field: "GraphicNickMaxWidth", Label: "Ширина графического ника, px", Min: 16, Max: 2000},
	{Section: adminSettingsSecMedia, Kind: adminSettingKindInt, Name: "graphic_nick_max_height", Field: "GraphicNickMaxHeight", Label: "Высота графического ника, px", Min: 8, Max: 2000},

	// Сервисы и команды.
	{Section: adminSettingsSecServices, Kind: adminSettingKindLines, Name: "service_links", Field: "ServiceLinks", Label: "Ссылки сервисов", MaxItems: 200, MaxLine: 500, Rows: 6, Hint: "Формат: Название | URL | Описание. URL — http(s):// или внутренний /путь. Строки с # игнорируются."},
	{Section: adminSettingsSecServices, Kind: adminSettingKindLines, Name: "service_commands", Field: "ServiceCommands", Label: "Команды чата", MaxItems: 200, MaxLine: 500, Rows: 6, Hint: "Формат: Название | Команда | Минимальные права | Описание. 0 — всем; строки с # игнорируются."},

	// Статистика.
	{Section: adminSettingsSecStats, Kind: adminSettingKindBool, Name: "stat_enabled", Field: "StatEnabled", Label: "Вести статистику"},
	{Section: adminSettingsSecStats, Kind: adminSettingKindBool, Name: "stat_dynamics", Field: "StatDynamics", Label: "Вести статистику по дням и месяцам", Hint: "Если выключено, сохраняются только общие счётчики."},
	{Section: adminSettingsSecStats, Kind: adminSettingKindBool, Name: "stat_personal", Field: "StatPersonal", Label: "Вести персональную статистику"},
	{Section: adminSettingsSecStats, Kind: adminSettingKindInt, Name: "stat_days", Field: "StatDays", Label: "Дней общей статистики", Min: 0, Max: 100000},
	{Section: adminSettingsSecStats, Kind: adminSettingKindInt, Name: "stat_months", Field: "StatMonths", Label: "Месяцев общей статистики", Min: 0, Max: 100000},
	{Section: adminSettingsSecStats, Kind: adminSettingKindInt, Name: "user_stat_days", Field: "UserStatDays", Label: "Дней персональной статистики", Min: 0, Max: 100000},
	{Section: adminSettingsSecStats, Kind: adminSettingKindInt, Name: "user_stat_months", Field: "UserStatMonths", Label: "Месяцев персональной статистики", Min: 0, Max: 100000},
	{Section: adminSettingsSecStats, Kind: adminSettingKindInt, Name: "join_history_size", Field: "JoinHistorySize", Label: "Хранить записей о входах", Min: 0, Max: 100000},
	{Section: adminSettingsSecStats, Kind: adminSettingKindInt, Name: "ban_history_size", Field: "BanHistorySize", Label: "Хранить записей об отказах", Min: 0, Max: 100000},
}

// Detector specs. Form names carry a detector prefix and are parsed into the
// nested Caps/Chars/Rep/Flood structs.
var (
	adminCapsSpecs = []adminSettingsSpec{
		{Kind: adminSettingKindBool, Name: "caps_enabled", Field: "Enabled", Label: "Включён", ErrorLabel: "CapsLock: включён"},
		{Kind: adminSettingKindInt, Name: "caps_min_length", Field: "MinLength", Label: "Мин. длина сообщения", ErrorLabel: "CapsLock: мин. длина сообщения", Min: 1, Max: 100000},
		{Kind: adminSettingKindInt, Name: "caps_long_length", Field: "LongLength", Label: "Граница длинного сообщения", ErrorLabel: "CapsLock: граница длинного сообщения", Min: 1, Max: 100000},
		{Kind: adminSettingKindInt, Name: "caps_short_percent", Field: "ShortPercent", Label: "Порог для коротких, %", ErrorLabel: "CapsLock: порог для коротких, %", Min: 0, Max: 100},
		{Kind: adminSettingKindInt, Name: "caps_long_percent", Field: "LongPercent", Label: "Порог для длинных, %", ErrorLabel: "CapsLock: порог для длинных, %", Min: 0, Max: 100},
		{Kind: adminSettingKindInt, Name: "caps_ban_seconds", Field: "BanSeconds", Label: "Бан, секунд", ErrorLabel: "CapsLock: бан, секунд", Min: 0, Max: adminMaxSeconds},
		{Kind: adminSettingKindInt, Name: "caps_pow", Field: "Pow", Label: "Множитель", ErrorLabel: "CapsLock: множитель", Min: 1, Max: 100},
		{Kind: adminSettingKindInt, Name: "caps_max_seconds", Field: "MaxSeconds", Label: "Максимум бана, секунд", ErrorLabel: "CapsLock: максимум бана, секунд", Min: 0, Max: adminMaxSeconds, Hint: "0 — без ограничения."},
		{Kind: adminSettingKindInt, Name: "caps_admin_level", Field: "AdminLevel", Label: "Не проверять с уровня", ErrorLabel: "CapsLock: не проверять с уровня", Min: 0, Max: 1001, Hint: "0 — отключить проверку, 1001 — не проверять никого."},
		{Kind: adminSettingKindSelectInt, Name: "caps_show", Field: "Show", Label: "Режим", ErrorLabel: "CapsLock: режим", Min: 0, Max: 2, Options: adminShowOptions},
	}
	adminCharsSpecs = []adminSettingsSpec{
		{Kind: adminSettingKindBool, Name: "chars_enabled", Field: "Enabled", Label: "Включён", ErrorLabel: "Повторы символов: включён"},
		{Kind: adminSettingKindInt, Name: "chars_num", Field: "Num", Label: "Символов подряд", ErrorLabel: "Повторы символов: символов подряд", Min: 1, Max: 100000},
		{Kind: adminSettingKindInt, Name: "chars_ban_seconds", Field: "BanSeconds", Label: "Бан, секунд", ErrorLabel: "Повторы символов: бан, секунд", Min: 0, Max: adminMaxSeconds},
		{Kind: adminSettingKindInt, Name: "chars_pow", Field: "Pow", Label: "Множитель", ErrorLabel: "Повторы символов: множитель", Min: 1, Max: 100},
		{Kind: adminSettingKindInt, Name: "chars_max_seconds", Field: "MaxSeconds", Label: "Максимум бана, секунд", ErrorLabel: "Повторы символов: максимум бана, секунд", Min: 0, Max: adminMaxSeconds, Hint: "0 — без ограничения."},
		{Kind: adminSettingKindInt, Name: "chars_admin_level", Field: "AdminLevel", Label: "Не проверять с уровня", ErrorLabel: "Повторы символов: не проверять с уровня", Min: 0, Max: 1001, Hint: "0 — отключить проверку, 1001 — не проверять никого."},
		{Kind: adminSettingKindSelectInt, Name: "chars_show", Field: "Show", Label: "Режим", ErrorLabel: "Повторы символов: режим", Min: 0, Max: 2, Options: adminShowOptions},
	}
	adminRepSpecs = []adminSettingsSpec{
		{Kind: adminSettingKindBool, Name: "rep_enabled", Field: "Enabled", Label: "Включён", ErrorLabel: "Повторы фраз: включён"},
		{Kind: adminSettingKindInt, Name: "rep_hist", Field: "Hist", Label: "История сообщений", ErrorLabel: "Повторы фраз: история сообщений", Min: 1, Max: 50},
		{Kind: adminSettingKindInt, Name: "rep_time_seconds", Field: "TimeSeconds", Label: "Окно, секунд", ErrorLabel: "Повторы фраз: окно, секунд", Min: 1, Max: adminMaxSeconds},
		{Kind: adminSettingKindInt, Name: "rep_num", Field: "Num", Label: "Повторов до бана", ErrorLabel: "Повторы фраз: повторов до бана", Min: 1, Max: 1000},
		{Kind: adminSettingKindInt, Name: "rep_ban1", Field: "Ban1", Label: "Бан 1, секунд", ErrorLabel: "Повторы фраз: бан 1, секунд", Min: 0, Max: adminMaxSeconds},
		{Kind: adminSettingKindInt, Name: "rep_ban2", Field: "Ban2", Label: "Бан 2, секунд", ErrorLabel: "Повторы фраз: бан 2, секунд", Min: 0, Max: adminMaxSeconds},
		{Kind: adminSettingKindInt, Name: "rep_ban3", Field: "Ban3", Label: "Бан 3, секунд", ErrorLabel: "Повторы фраз: бан 3, секунд", Min: 0, Max: adminMaxSeconds},
		{Kind: adminSettingKindBool, Name: "rep_alert", Field: "Alert", Label: "Предупреждать до бана", ErrorLabel: "Повторы фраз: предупреждать до бана"},
		{Kind: adminSettingKindInt, Name: "rep_admin_level", Field: "AdminLevel", Label: "Не проверять с уровня", ErrorLabel: "Повторы фраз: не проверять с уровня", Min: 0, Max: 1001, Hint: "0 — отключить проверку, 1001 — не проверять никого."},
		{Kind: adminSettingKindSelectInt, Name: "rep_show", Field: "Show", Label: "Режим", ErrorLabel: "Повторы фраз: режим", Min: 0, Max: 2, Options: adminShowOptions},
	}
	adminFloodBaseSpecs = []adminSettingsSpec{
		{Kind: adminSettingKindInt, Name: "flood_admin_level", Field: "AdminLevel", Label: "Не проверять с уровня", ErrorLabel: "Флуд: не проверять с уровня", Min: 0, Max: 1001, Hint: "0 — отключить проверку, 1001 — не проверять никого."},
		{Kind: adminSettingKindBool, Name: "flood_notify_admins", Field: "NotifyAdmins", Label: "Уведомлять администраторов", ErrorLabel: "Флуд: уведомлять администраторов"},
		{Kind: adminSettingKindSelectInt, Name: "flood_show", Field: "Show", Label: "Режим", ErrorLabel: "Флуд: режим", Min: 0, Max: 2, Options: adminShowOptions},
	}
)

var (
	adminEventGeneralSpecs = []adminSettingsSpec{
		{Kind: adminSettingKindBool, Name: "ev_enabled", Field: "Enabled", Label: "События включены", ErrorLabel: "События: включены"},
		{Kind: adminSettingKindInt, Name: "ev_history_size", Field: "HistorySize", Label: "История событий, записей", ErrorLabel: "События: история, записей", Min: 0, Max: 100000},
		{Kind: adminSettingKindInt, Name: "ev_focus_idle_seconds", Field: "FocusIdle", Label: "Простой окна, секунд", ErrorLabel: "События: простой окна, секунд", Min: 0, Max: adminMaxSeconds},
		{Kind: adminSettingKindInt, Name: "ev_focus_inactive_seconds", Field: "FocusInactive", Label: "Неактивность, секунд", ErrorLabel: "События: неактивность, секунд", Min: 0, Max: adminMaxSeconds},
	}
	adminEventPrefDefs = []struct {
		Field  string
		Prefix string
		Title  string
	}{
		{Field: "MentionFirst", Prefix: "ev_mention_first", Title: "Упоминание (первое)"},
		{Field: "MentionRepeat", Prefix: "ev_mention_repeat", Title: "Упоминание (повтор)"},
		{Field: "PrivateFirst", Prefix: "ev_private_first", Title: "Личное сообщение (первое)"},
		{Field: "PrivateRepeat", Prefix: "ev_private_repeat", Title: "Личное сообщение (повтор)"},
		{Field: "Join", Prefix: "ev_join", Title: "Вход в чат"},
		{Field: "Notice", Prefix: "ev_notice", Title: "Уведомление"},
	}
)

func adminEventPrefSpecs(prefix, title string) []adminSettingsSpec {
	return []adminSettingsSpec{
		{Kind: adminSettingKindBool, Name: prefix + "_notify", Field: "Notify", Label: "Уведомление", ErrorLabel: title + ": уведомление"},
		{Kind: adminSettingKindBool, Name: prefix + "_sound", Field: "Sound", Label: "Звук", ErrorLabel: title + ": звук"},
		{Kind: adminSettingKindBool, Name: prefix + "_save", Field: "Save", Label: "Сохранять в истории", ErrorLabel: title + ": сохранять в истории"},
		{Kind: adminSettingKindInt, Name: prefix + "_cooldown", Field: "CooldownSeconds", Label: "Задержка, секунд", ErrorLabel: title + ": задержка, секунд", Min: 0, Max: adminMaxSeconds},
	}
}

// adminFloodRuleSpecs builds the specs for one FloodRule. The index is the
// zero-based rule number; form names are rule_<index>_*.
func adminFloodRuleSpecs(index int) (window, bytes, messages, smiles, mat []adminSettingsSpec) {
	prefix := fmt.Sprintf("rule_%d_", index)
	n := index + 1
	window = []adminSettingsSpec{
		{Kind: adminSettingKindInt, Name: prefix + "window_seconds", Field: "WindowSeconds", Label: "Окно, секунд", ErrorLabel: fmt.Sprintf("Правило %d: окно, секунд", n), Min: 1, Max: adminMaxSeconds},
	}
	makeThreshold := func(group, code string) []adminSettingsSpec {
		p := prefix + code
		return []adminSettingsSpec{
			{Kind: adminSettingKindInt, Name: p + "_limit", Field: "Limit", Label: "Лимит", ErrorLabel: fmt.Sprintf("Правило %d, %s: лимит", n, group), Min: 0, Max: adminMaxThreshold, Hint: "0 — срабатывать при любом значении."},
			{Kind: adminSettingKindInt, Name: p + "_ban_seconds", Field: "BanSeconds", Label: "Бан, секунд", ErrorLabel: fmt.Sprintf("Правило %d, %s: бан, секунд", n, group), Min: 0, Max: adminMaxSeconds},
			{Kind: adminSettingKindInt, Name: p + "_pow", Field: "Pow", Label: "Множитель", ErrorLabel: fmt.Sprintf("Правило %d, %s: множитель", n, group), Min: 1, Max: 100},
			{Kind: adminSettingKindInt, Name: p + "_max", Field: "Max", Label: "Максимум бана, секунд", ErrorLabel: fmt.Sprintf("Правило %d, %s: максимум бана, секунд", n, group), Min: 0, Max: adminMaxSeconds, Hint: "0 — без ограничения."},
		}
	}
	bytes = makeThreshold("текст", "bytes")
	messages = makeThreshold("сообщения", "messages")
	smiles = makeThreshold("смайлики", "smiles")
	mat = makeThreshold("мат", "mat")
	return window, bytes, messages, smiles, mat
}

func viewAdminSettingKind(kind string) string {
	switch kind {
	case adminSettingKindInt:
		return "int"
	case adminSettingKindBool:
		return "bool"
	case adminSettingKindLines:
		return "lines"
	case adminSettingKindSelectInt, adminSettingKindSelectStr:
		return "select"
	default:
		return "text"
	}
}

func buildAdminSettingField(target reflect.Value, spec adminSettingsSpec, options []adminSettingOption) adminSettingField {
	field := adminSettingField{
		Kind:    viewAdminSettingKind(spec.Kind),
		Name:    spec.Name,
		Label:   spec.Label,
		Hint:    spec.Hint,
		Min:     spec.Min,
		Max:     spec.Max,
		MaxLen:  spec.MaxLen,
		Rows:    spec.Rows,
		Options: spec.Options,
	}
	if options != nil {
		field.Options = options
	}
	if field.Rows <= 0 {
		field.Rows = 5
	}
	fv := target.FieldByName(spec.Field)
	if !fv.IsValid() {
		return field
	}
	switch spec.Kind {
	case adminSettingKindInt, adminSettingKindSelectInt:
		field.Int = int(fv.Int())
		field.Text = strconv.Itoa(field.Int)
	case adminSettingKindBool:
		field.Bool = fv.Bool()
	case adminSettingKindText, adminSettingKindSelectStr:
		field.Text = fv.String()
	case adminSettingKindLines:
		if list, ok := fv.Interface().([]string); ok {
			field.Text = strings.Join(list, "\n")
		}
	}
	return field
}

func buildAdminSettingFields(target any, specs []adminSettingsSpec) []adminSettingField {
	rv := reflect.ValueOf(target)
	if rv.Kind() == reflect.Pointer {
		rv = rv.Elem()
	}
	fields := make([]adminSettingField, 0, len(specs))
	for _, spec := range specs {
		fields = append(fields, buildAdminSettingField(rv, spec, nil))
	}
	return fields
}

func buildAdminSettingsSections(cfg *settings.Settings, specs []adminSettingsSpec, options map[string][]adminSettingOption) []adminSettingsSection {
	target := reflect.ValueOf(cfg).Elem()
	var sections []adminSettingsSection
	for _, spec := range specs {
		if len(sections) == 0 || sections[len(sections)-1].Title != spec.Section {
			sections = append(sections, adminSettingsSection{Title: spec.Section})
		}
		last := &sections[len(sections)-1]
		last.Fields = append(last.Fields, buildAdminSettingField(target, spec, options[spec.Name]))
	}
	return sections
}

func buildAdminDetectorView(cfg *settings.Settings) adminDetectorView {
	view := adminDetectorView{
		Sections: []adminSettingsSection{
			{Title: "CapsLock", Fields: buildAdminSettingFields(&cfg.Caps, adminCapsSpecs)},
			{Title: "Повторы символов", Fields: buildAdminSettingFields(&cfg.Chars, adminCharsSpecs)},
			{Title: "Повторы фраз", Fields: buildAdminSettingFields(&cfg.Rep, adminRepSpecs)},
		},
		Flood:     buildAdminSettingFields(&cfg.Flood, adminFloodBaseSpecs),
		RuleCount: len(cfg.Flood.Rules),
	}
	for i := range cfg.Flood.Rules {
		rule := &cfg.Flood.Rules[i]
		window, bytes, messages, smiles, mat := adminFloodRuleSpecs(i)
		view.Rules = append(view.Rules, adminFloodRuleView{
			Index:    i,
			Window:   buildAdminSettingFields(rule, window)[0],
			Bytes:    buildAdminSettingFields(&rule.Bytes, bytes),
			Messages: buildAdminSettingFields(&rule.Messages, messages),
			Smiles:   buildAdminSettingFields(&rule.Smiles, smiles),
			Mat:      buildAdminSettingFields(&rule.Mat, mat),
		})
	}
	return view
}

func buildAdminEventView(cfg *settings.Settings) adminEventView {
	view := adminEventView{
		General: buildAdminSettingFields(&cfg.Events, adminEventGeneralSpecs),
		Prefs:   make([]adminEventPrefView, 0, len(adminEventPrefDefs)),
	}
	events := reflect.ValueOf(&cfg.Events).Elem()
	for _, def := range adminEventPrefDefs {
		pref := events.FieldByName(def.Field)
		if !pref.IsValid() {
			continue
		}
		view.Prefs = append(view.Prefs, adminEventPrefView{
			Title:  def.Title,
			Fields: buildAdminSettingFields(pref.Addr().Interface(), adminEventPrefSpecs(def.Prefix, def.Title)),
		})
	}
	return view
}

// adminSettingsBinder parses POST values that apply to settings forms. It
// collects human-readable errors instead of panicking on malformed input.
type adminSettingsBinder struct {
	r    *http.Request
	errs []string
}

func (b *adminSettingsBinder) addErr(label, msg string) {
	if len(b.errs) >= 20 {
		return
	}
	b.errs = append(b.errs, fmt.Sprintf("Поле «%s»: %s.", label, msg))
}

func (b *adminSettingsBinder) err() error {
	if len(b.errs) == 0 {
		return nil
	}
	if len(b.errs) > 5 {
		return errors.New(strings.Join(b.errs[:5], " ") + fmt.Sprintf(" И ещё ошибок: %d.", len(b.errs)-5))
	}
	return errors.New(strings.Join(b.errs, " "))
}

func (b *adminSettingsBinder) int(label, name string, min, max int) int {
	raw := strings.TrimSpace(b.r.PostFormValue(name))
	if raw == "" {
		b.addErr(label, "не заполнено")
		return 0
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		b.addErr(label, "должно быть целым числом")
		return 0
	}
	if min > max {
		b.addErr(label, "внутренняя ошибка диапазона")
		return 0
	}
	if n < min || n > max {
		b.addErr(label, fmt.Sprintf("допустимо от %d до %d", min, max))
		return 0
	}
	return n
}

func (b *adminSettingsBinder) text(label, name string, required bool, maxLen int) string {
	value := strings.TrimSpace(b.r.PostFormValue(name))
	if required && value == "" {
		b.addErr(label, "не заполнено")
		return ""
	}
	if maxLen > 0 && runeLen(value) > maxLen {
		b.addErr(label, fmt.Sprintf("слишком длинное (максимум %d символов)", maxLen))
		return ""
	}
	return value
}

func (b *adminSettingsBinder) checked(name string) bool {
	return b.r.PostFormValue(name) != ""
}

func (b *adminSettingsBinder) lines(label, name string, maxItems, maxLine int) []string {
	raw := strings.TrimSpace(b.r.PostFormValue(name))
	if raw == "" {
		return []string{}
	}
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	parts := strings.Split(raw, "\n")
	out := make([]string, 0, len(parts))
	for _, line := range parts {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if maxLine > 0 && runeLen(line) > maxLine {
			b.addErr(label, fmt.Sprintf("строка слишком длинная (максимум %d символов)", maxLine))
			return nil
		}
		out = append(out, line)
	}
	if maxItems > 0 && len(out) > maxItems {
		b.addErr(label, fmt.Sprintf("слишком много строк (максимум %d)", maxItems))
		return nil
	}
	return out
}

func applyAdminSettingSpecs(b *adminSettingsBinder, target reflect.Value, specs []adminSettingsSpec) {
	for _, spec := range specs {
		fv := target.FieldByName(spec.Field)
		if !fv.IsValid() || !fv.CanSet() {
			b.addErr(spec.errorLabel(), "внутренняя ошибка (поле не найдено)")
			continue
		}
		switch spec.Kind {
		case adminSettingKindInt, adminSettingKindSelectInt:
			fv.SetInt(int64(b.int(spec.errorLabel(), spec.Name, spec.Min, spec.Max)))
		case adminSettingKindBool:
			fv.SetBool(b.checked(spec.Name))
		case adminSettingKindText, adminSettingKindSelectStr:
			fv.SetString(b.text(spec.errorLabel(), spec.Name, spec.Required, spec.MaxLen))
		case adminSettingKindLines:
			fv.Set(reflect.ValueOf(b.lines(spec.errorLabel(), spec.Name, spec.MaxItems, spec.MaxLine)))
		default:
			b.addErr(spec.errorLabel(), "неизвестный тип поля")
		}
	}
}

func applyAdminSettingsForm(r *http.Request, next *settings.Settings) error {
	b := &adminSettingsBinder{r: r}
	applyAdminSettingSpecs(b, reflect.ValueOf(next).Elem(), adminSettingsSpecs)
	if next.AdminEmail != "" && !domain.ValidEmail(next.AdminEmail) {
		b.addErr("E-mail администратора", "указан некорректно")
	}
	if !slices.Contains(domain.AllowedThemes, next.DefaultTheme) {
		b.addErr("Тема по умолчанию", "недопустимое значение")
	}
	if next.MsgMaxHTML < next.MsgMaxText {
		b.addErr("Максимальная длина HTML", "должна быть не меньше максимальной длины текста")
	}
	return b.err()
}

func applyAdminDetectorsForm(r *http.Request, next *settings.Settings) error {
	b := &adminSettingsBinder{r: r}
	applyAdminSettingSpecs(b, reflect.ValueOf(&next.Caps).Elem(), adminCapsSpecs)
	applyAdminSettingSpecs(b, reflect.ValueOf(&next.Chars).Elem(), adminCharsSpecs)
	applyAdminSettingSpecs(b, reflect.ValueOf(&next.Rep).Elem(), adminRepSpecs)
	applyAdminSettingSpecs(b, reflect.ValueOf(&next.Flood).Elem(), adminFloodBaseSpecs)

	rawCount := strings.TrimSpace(r.PostFormValue("rule_count"))
	ruleCount, err := strconv.Atoi(rawCount)
	if err != nil || ruleCount < 0 || ruleCount > adminMaxFloodRules {
		b.addErr("Количество правил флуда", fmt.Sprintf("должно быть от 0 до %d", adminMaxFloodRules))
		return b.err()
	}
	rules := make([]settings.FloodRule, ruleCount)
	for i := 0; i < ruleCount; i++ {
		window, bytes, messages, smiles, mat := adminFloodRuleSpecs(i)
		applyAdminSettingSpecs(b, reflect.ValueOf(&rules[i]).Elem(), window)
		applyAdminSettingSpecs(b, reflect.ValueOf(&rules[i].Bytes).Elem(), bytes)
		applyAdminSettingSpecs(b, reflect.ValueOf(&rules[i].Messages).Elem(), messages)
		applyAdminSettingSpecs(b, reflect.ValueOf(&rules[i].Smiles).Elem(), smiles)
		applyAdminSettingSpecs(b, reflect.ValueOf(&rules[i].Mat).Elem(), mat)
	}
	next.Flood.Rules = rules
	return b.err()
}

func applyAdminEventsForm(r *http.Request, next *settings.Settings) error {
	b := &adminSettingsBinder{r: r}
	applyAdminSettingSpecs(b, reflect.ValueOf(&next.Events).Elem(), adminEventGeneralSpecs)
	events := reflect.ValueOf(&next.Events).Elem()
	for _, def := range adminEventPrefDefs {
		pref := events.FieldByName(def.Field)
		if !pref.IsValid() {
			b.addErr(def.Title, "внутренняя ошибка (событие не найдено)")
			continue
		}
		applyAdminSettingSpecs(b, pref, adminEventPrefSpecs(def.Prefix, def.Title))
	}
	return b.err()
}

// settingsChangeDetails returns a compact list of changed top-level JSON keys.
func settingsChangeDetails(before, after *settings.Settings) string {
	b1, err1 := json.Marshal(before)
	b2, err2 := json.Marshal(after)
	if err1 != nil || err2 != nil {
		return "настройки изменены"
	}
	var m1, m2 map[string]json.RawMessage
	if json.Unmarshal(b1, &m1) != nil || json.Unmarshal(b2, &m2) != nil {
		return "настройки изменены"
	}
	var changed []string
	for key, value := range m1 {
		if other, ok := m2[key]; !ok || string(other) != string(value) {
			changed = append(changed, key)
		}
	}
	for key := range m2 {
		if _, ok := m1[key]; !ok {
			changed = append(changed, key)
		}
	}
	if len(changed) == 0 {
		return "без изменений"
	}
	sort.Strings(changed)
	return "изменено: " + strings.Join(changed, ", ")
}

func (s *Server) handleAdminSettingsGet(w http.ResponseWriter, r *http.Request) {
	actor, access, ok := s.requireRightOrOwner(w, r, "admin_chat")
	if !ok {
		return
	}
	cfg := s.set.Get()
	rooms, err := s.st.ListRooms(r.Context())
	if err != nil {
		s.log.Warn("list rooms for settings", "err", err)
		s.renderMessage(w, r, http.StatusInternalServerError, "Ошибка", "Не удалось загрузить список комнат.")
		return
	}
	roomOptions := make([]adminSettingOption, 0, len(rooms)+1)
	foundDefault := false
	for i := range rooms {
		room := &rooms[i]
		label := room.Name
		if room.Title != "" {
			label = room.Name + " — " + room.Title
		}
		roomOptions = append(roomOptions, adminSettingOption{Value: room.Name, Label: label})
		if room.Name == cfg.DefaultRoom {
			foundDefault = true
		}
	}
	if !foundDefault && cfg.DefaultRoom != "" {
		roomOptions = append(roomOptions, adminSettingOption{
			Value: cfg.DefaultRoom, Label: cfg.DefaultRoom + " — не найдена",
		})
	}
	themeOptions := make([]adminSettingOption, 0, len(domain.AllowedThemes))
	for _, theme := range domain.AllowedThemes {
		label := theme
		if theme == "def" {
			label = "def — стандартная"
		}
		themeOptions = append(themeOptions, adminSettingOption{Value: theme, Label: label})
	}
	options := map[string][]adminSettingOption{
		"default_room":  roomOptions,
		"default_theme": themeOptions,
	}
	owner := s.isOwner(actor)
	data := map[string]any{
		"Title":    "Настройки чата",
		"AdminTab": "settings",
		"Access":   access,
		"IsOwner":  owner,
		"Sections": buildAdminSettingsSections(cfg, adminSettingsSpecs, options),
	}
	if owner {
		data["Detectors"] = buildAdminDetectorView(cfg)
		data["Events"] = buildAdminEventView(cfg)
	}
	s.render(w, r, http.StatusOK, "admin_settings", data)
}

func (s *Server) handleAdminSettingsPost(w http.ResponseWriter, r *http.Request) {
	actor, _, ok := s.requireRightOrOwner(w, r, "admin_chat")
	if !ok {
		return
	}
	_ = r.ParseForm()
	next := s.set.Clone()
	if err := applyAdminSettingsForm(r, &next); err != nil {
		s.redirectWithFlash(w, r, "/admin/settings", "error", err.Error())
		return
	}
	if _, err := s.st.GetRoom(r.Context(), next.DefaultRoom); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.redirectWithFlash(w, r, "/admin/settings", "error",
				"Комната по умолчанию «"+next.DefaultRoom+"» не найдена.")
			return
		}
		s.log.Warn("check default room", "room", next.DefaultRoom, "err", err)
		s.redirectWithFlash(w, r, "/admin/settings", "error", "Не удалось проверить комнату по умолчанию.")
		return
	}
	before := s.set.Get()
	if err := s.set.Replace(r.Context(), next); err != nil {
		s.log.Error("replace settings", "err", err)
		s.redirectWithFlash(w, r, "/admin/settings", "error", "Не удалось сохранить настройки: "+err.Error())
		return
	}
	details := settingsChangeDetails(before, s.set.Get())
	s.adminLogAction(r.Context(), actor, "settings", "", details, s.clientIP(r))
	s.redirectWithFlash(w, r, "/admin/settings", "ok", "Настройки сохранены.")
}

func (s *Server) handleAdminSettingsDetectorsPost(w http.ResponseWriter, r *http.Request) {
	actor, _, ok := s.requireOwner(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	next := s.set.Clone()
	if err := applyAdminDetectorsForm(r, &next); err != nil {
		s.redirectWithFlash(w, r, "/admin/settings", "error", err.Error())
		return
	}
	before := s.set.Get()
	if err := s.set.Replace(r.Context(), next); err != nil {
		s.log.Error("replace detector settings", "err", err)
		s.redirectWithFlash(w, r, "/admin/settings", "error", "Не удалось сохранить детекторы: "+err.Error())
		return
	}
	details := settingsChangeDetails(before, s.set.Get())
	s.adminLogAction(r.Context(), actor, "settings", "детекторы", details, s.clientIP(r))
	s.redirectWithFlash(w, r, "/admin/settings", "ok", "Детекторы сохранены.")
}

func (s *Server) handleAdminSettingsEventsPost(w http.ResponseWriter, r *http.Request) {
	actor, _, ok := s.requireOwner(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	next := s.set.Clone()
	if err := applyAdminEventsForm(r, &next); err != nil {
		s.redirectWithFlash(w, r, "/admin/settings", "error", err.Error())
		return
	}
	before := s.set.Get()
	if err := s.set.Replace(r.Context(), next); err != nil {
		s.log.Error("replace event settings", "err", err)
		s.redirectWithFlash(w, r, "/admin/settings", "error", "Не удалось сохранить события: "+err.Error())
		return
	}
	details := settingsChangeDetails(before, s.set.Get())
	s.adminLogAction(r.Context(), actor, "settings", "события", details, s.clientIP(r))
	s.redirectWithFlash(w, r, "/admin/settings", "ok", "События сохранены.")
}
