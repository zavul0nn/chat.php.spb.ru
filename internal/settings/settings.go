// Package settings contains admin-editable chat settings. They are stored as
// one JSON document in the settings table, so new fields automatically get
// their defaults after an upgrade.
package settings

import "strings"

const (
	// NewRegistrationMode values.
	RegModeEveryone   = 0
	RegModeDisabled   = 1
	RegModeAuthed     = 2
	RegModeAdmins100  = 3
	RegModeAdmins900  = 4
	RegModeAdmins1000 = 5

	// JoinMode / TalkMode / TalkPrivMode / ViewMode values.
	ModeEveryone = 0
	ModeAuthed   = 1
	ModeGood     = 2 // good is 0 or 1
	ModeApproved = 3 // good is 1
	ModeAdmins   = 4
)

// ThresholdBan describes a flood threshold and its punishment.
type ThresholdBan struct {
	Limit      int `json:"limit"`
	BanSeconds int `json:"ban_seconds"`
	Pow        int `json:"pow"`
	Max        int `json:"max"`
}

// FloodRule is one time window of the message flood detector. Each counter may
// trigger its own ban; zero means "any occurrence".
type FloodRule struct {
	WindowSeconds int          `json:"window_seconds"`
	Bytes         ThresholdBan `json:"bytes"`
	Messages      ThresholdBan `json:"messages"`
	Smiles        ThresholdBan `json:"smiles"`
	Mat           ThresholdBan `json:"mat"`
}

type FloodSettings struct {
	Rules        []FloodRule `json:"rules"`
	AdminLevel   int         `json:"admin_level"`
	NotifyAdmins bool        `json:"notify_admins"`
	Show         int         `json:"show"` // 0 show phrase, 1 silent, 2 do not ban
}

type CapsSettings struct {
	Enabled      bool `json:"enabled"`
	MinLength    int  `json:"min_length"`
	LongLength   int  `json:"long_length"`
	ShortPercent int  `json:"short_percent"`
	LongPercent  int  `json:"long_percent"`
	BanSeconds   int  `json:"ban_seconds"`
	Pow          int  `json:"pow"`
	MaxSeconds   int  `json:"max_seconds"`
	AdminLevel   int  `json:"admin_level"`
	Show         int  `json:"show"`
}

type CharsSettings struct {
	Enabled    bool `json:"enabled"`
	Num        int  `json:"num"`
	BanSeconds int  `json:"ban_seconds"`
	Pow        int  `json:"pow"`
	MaxSeconds int  `json:"max_seconds"`
	AdminLevel int  `json:"admin_level"`
	Show       int  `json:"show"`
}

type RepSettings struct {
	Enabled     bool `json:"enabled"`
	Hist        int  `json:"hist"`
	TimeSeconds int  `json:"time_seconds"`
	Num         int  `json:"num"`
	Ban1        int  `json:"ban1"`
	Ban2        int  `json:"ban2"`
	Ban3        int  `json:"ban3"`
	Alert       bool `json:"alert"`
	AdminLevel  int  `json:"admin_level"`
	Show        int  `json:"show"`
}

// EventPref is the admin default for one event type.
type EventPref struct {
	Notify          bool `json:"notify"`
	Sound           bool `json:"sound"`
	Save            bool `json:"save"`
	CooldownSeconds int  `json:"cooldown_seconds"`
}

type EventSettings struct {
	Enabled       bool      `json:"enabled"`
	HistorySize   int       `json:"history_size"`
	FocusIdle     int       `json:"focus_idle_seconds"`
	FocusInactive int       `json:"focus_inactive_seconds"`
	MentionFirst  EventPref `json:"mention_first"`
	MentionRepeat EventPref `json:"mention_repeat"`
	PrivateFirst  EventPref `json:"private_first"`
	PrivateRepeat EventPref `json:"private_repeat"`
	Join          EventPref `json:"join"`
	Notice        EventPref `json:"notice"`
}

// Settings is the whole chat configuration editable from the admin panel.
type Settings struct {
	Version int `json:"version"`

	// General
	Title                string `json:"title"`
	AdminEmail           string `json:"admin_email"`
	DefaultRoom          string `json:"default_room"`
	DefaultTheme         string `json:"default_theme"`
	HistorySize          int    `json:"history_size"`
	MessageRetentionDays int    `json:"message_retention_days"`
	PingIntervalSeconds  int    `json:"ping_interval_seconds"`
	LeaveTimeoutSeconds  int    `json:"leave_timeout_seconds"`
	MaxConnectionsPerIP  int    `json:"max_connections_per_ip"`
	ConnectionsPerMinute int    `json:"connections_per_minute"`
	IPBlockSeconds       int    `json:"ip_block_seconds"`
	LoginMaxAttempts     int    `json:"login_max_attempts"`
	LoginWindowSeconds   int    `json:"login_window_seconds"`
	LoginBlockSeconds    int    `json:"login_block_seconds"`
	PasswordMinLength    int    `json:"password_min_length"`

	// Registration and entry
	NewRegistrationMode int    `json:"new_registration_mode"`
	JoinMode            int    `json:"join_mode"`
	TalkMode            int    `json:"talk_mode"`
	TalkPrivMode        int    `json:"talk_priv_mode"`
	ViewMode            int    `json:"view_mode"`
	ShowGuestLogin      bool   `json:"show_guest_login"`
	GuestNick           string `json:"guest_nick"`
	BadNicks            string `json:"bad_nicks"`
	BadNickBanMinutes   int    `json:"bad_nick_ban_minutes"`
	MatNickAdminLevel   int    `json:"mat_nick_admin_level"`
	MatNickBanSeconds   int    `json:"mat_nick_ban_seconds"`
	NickMaxRepeat       int    `json:"nick_max_repeat"`
	NickMaxSymbols      int    `json:"nick_max_symbols"`
	NickMaxUpper        int    `json:"nick_max_upper"`
	NickFirstCharMode   int    `json:"nick_first_char_mode"`
	OnlineLimit         int    `json:"online_limit"`
	IdleKickMinutes     int    `json:"idle_kick_minutes"`
	TranslitDefault     bool   `json:"translit_default"`
	TranslitUserAllowed bool   `json:"translit_user_allowed"`
	IgnoreMax           int    `json:"ignore_max"`
	IgnoreTTLDays       int    `json:"ignore_ttl_days"`

	// Messages and appearance
	MsgMaxText         int      `json:"msg_max_text"`
	MsgMaxHTML         int      `json:"msg_max_html"`
	MsgMaxSmiles       int      `json:"msg_max_smiles"`
	MsgMaxURLs         int      `json:"msg_max_urls"`
	ParseSmiles        bool     `json:"parse_smiles"`
	ParseURLs          bool     `json:"parse_urls"`
	PutLastNick        bool     `json:"put_last_nick"`
	AwayShow           bool     `json:"away_show"`
	AwayTimeMinutes    int      `json:"away_time_minutes"`
	AwaySize           int      `json:"away_size"`
	ShowTime           int      `json:"show_time"`
	TimeType           int      `json:"time_type"`
	TimezoneOffsetSecs int      `json:"timezone_offset_seconds"`
	Statuses           []string `json:"statuses"`
	TopicTimeMinutes   int      `json:"topic_time_minutes"`
	TopicOld           int      `json:"topic_old"`
	TopicIndex         bool     `json:"topic_index"`
	EventsEnabled      bool     `json:"events_enabled"`
	TotalIgnore        []string `json:"total_ignore"`
	JoinPhrasesMale    []string `json:"join_phrases_male"`
	JoinPhrasesFemale  []string `json:"join_phrases_female"`
	JoinPhrasesUser    []string `json:"join_phrases_user"`
	PartPhrasesMale    []string `json:"part_phrases_male"`
	PartPhrasesFemale  []string `json:"part_phrases_female"`
	PartPhrasesUser    []string `json:"part_phrases_user"`

	// Photos and graphic nicks
	PhotoMaxFileMB       int      `json:"photo_max_file_mb"`
	PhotoAlbumQuotaMB    int      `json:"photo_album_quota_mb"`
	PhotoMaxWidth        int      `json:"photo_max_width"`
	PhotoMaxHeight       int      `json:"photo_max_height"`
	PhotoPerPage         int      `json:"photo_per_page"`
	GraphicNickMaxFileKB int      `json:"graphic_nick_max_file_kb"`
	GraphicNickMaxWidth  int      `json:"graphic_nick_max_width"`
	GraphicNickMaxHeight int      `json:"graphic_nick_max_height"`
	ServiceLinks         []string `json:"service_links"`
	ServiceCommands      []string `json:"service_commands"`
	NewsHTML             string   `json:"news_html"`
	RulesHTML            string   `json:"rules_html"`

	// Statistics
	StatEnabled     bool `json:"stat_enabled"`
	StatDynamics    bool `json:"stat_dynamics"`
	StatPersonal    bool `json:"stat_personal"`
	StatDays        int  `json:"stat_days"`
	StatMonths      int  `json:"stat_months"`
	UserStatDays    int  `json:"user_stat_days"`
	UserStatMonths  int  `json:"user_stat_months"`
	JoinHistorySize int  `json:"join_history_size"`
	BanHistorySize  int  `json:"ban_history_size"`

	// Permissions: access level thresholds, legacy $admcmd names.
	Rights map[string]int `json:"rights"`

	// Detectors
	Caps  CapsSettings  `json:"caps"`
	Chars CharsSettings `json:"chars"`
	Rep   RepSettings   `json:"rep"`
	Flood FloodSettings `json:"flood"`

	// Event defaults
	Events EventSettings `json:"events"`
}

// Defaults returns a fresh Settings with the legacy chat defaults.
const defaultRulesHTML = `<p>Вход в чат означает согласие с правилами.</p>
<ol>
<li>Уважайте других участников: без оскорблений, угроз, травли и разжигания вражды.</li>
<li>Не публикуйте личные данные других людей без их согласия.</li>
<li>Не спамьте, не флудите и не рекламируйте сторонние ресурсы без разрешения администрации.</li>
<li>Не выдавайте себя за администрацию и не обходите баны и ограничения.</li>
<li>Сообщения 18+, шок-контент и незаконные материалы запрещены.</li>
<li>За нарушение правил возможны предупреждение, ограничение доступа или бан.</li>
<li>Администрация вправе удалять сообщения и ограничивать доступ для поддержания порядка.</li>
</ol>`

func Defaults() Settings {
	return Settings{
		Version:              1,
		Title:                "CHAT.PHP.SPB.RU",
		DefaultRoom:          "main",
		DefaultTheme:         "def",
		HistorySize:          50,
		MessageRetentionDays: 30,
		PingIntervalSeconds:  15,
		LeaveTimeoutSeconds:  120,
		MaxConnectionsPerIP:  10,
		ConnectionsPerMinute: 9,
		IPBlockSeconds:       600,
		LoginMaxAttempts:     10,
		LoginWindowSeconds:   600,
		LoginBlockSeconds:    900,
		PasswordMinLength:    8,

		NewRegistrationMode: RegModeEveryone,
		JoinMode:            ModeEveryone,
		TalkMode:            ModeEveryone,
		TalkPrivMode:        ModeEveryone,
		ViewMode:            ModeEveryone,
		ShowGuestLogin:      true,
		GuestNick:           "Гость",
		BadNicks:            "*admin* *админ* *moder* *owner* *владелец* *chat*",
		BadNickBanMinutes:   60,
		MatNickAdminLevel:   10,
		MatNickBanSeconds:   3600,
		NickMaxRepeat:       3,
		NickMaxSymbols:      3,
		NickMaxUpper:        4,
		NickFirstCharMode:   1,
		OnlineLimit:         200,
		IdleKickMinutes:     0,
		TranslitDefault:     false,
		TranslitUserAllowed: true,
		IgnoreMax:           20,
		IgnoreTTLDays:       10,

		MsgMaxText:           1000,
		MsgMaxHTML:           1300,
		MsgMaxSmiles:         4,
		MsgMaxURLs:           3,
		ParseSmiles:          true,
		ParseURLs:            true,
		PutLastNick:          true,
		AwayShow:             true,
		AwayTimeMinutes:      15,
		AwaySize:             50,
		ShowTime:             1,
		TimeType:             2,
		TimezoneOffsetSecs:   0,
		Statuses:             defaultStatuses(),
		TopicTimeMinutes:     90,
		TopicOld:             1,
		EventsEnabled:        true,
		JoinPhrasesMale:      []string{"к нам пришел {@nick}", "в чат вошел {@nick}"},
		JoinPhrasesFemale:    []string{"к нам пришла {@nick}", "в чат вошла {@nick}"},
		JoinPhrasesUser:      []string{"к нам приходит {@nick}", "в чат входит {@nick}"},
		PartPhrasesMale:      []string{"{@nick} ушел", "{@nick} вышел", "{@nick} покинул чат"},
		PartPhrasesFemale:    []string{"{@nick} ушла", "{@nick} вышла", "{@nick} покинула чат"},
		PartPhrasesUser:      []string{"{@nick} уходит", "{@nick} выходит", "{@nick} покидает чат"},
		PhotoMaxFileMB:       25,
		PhotoAlbumQuotaMB:    500,
		PhotoMaxWidth:        8000,
		PhotoMaxHeight:       8000,
		PhotoPerPage:         30,
		GraphicNickMaxFileKB: 50,
		GraphicNickMaxWidth:  100,
		GraphicNickMaxHeight: 20,
		ServiceLinks: []string{
			"Люди | /people | Каталог анкет",
			"Фото | /photos | Фотографии пользователей",
			"Справка | /help | Команды и возможности",
		},
		ServiceCommands: []string{
			"Проверить связь | /ping | 0 | Задержка до сервера",
			"Кто в чате | /who | 0 | Список присутствующих",
			"Отошёл | /away | 0 | Статус «отошёл»",
		},
		RulesHTML: defaultRulesHTML,

		StatEnabled:     true,
		StatDynamics:    true,
		StatPersonal:    true,
		StatDays:        30,
		StatMonths:      24,
		UserStatDays:    15,
		UserStatMonths:  24,
		JoinHistorySize: 50,
		BanHistorySize:  50,

		Rights: defaultRights(),

		Caps: CapsSettings{
			Enabled: true, MinLength: 25, LongLength: 40,
			ShortPercent: 70, LongPercent: 50,
			BanSeconds: 10, Pow: 2, MaxSeconds: 7200, AdminLevel: 10, Show: 0,
		},
		Chars: CharsSettings{
			Enabled: true, Num: 10, BanSeconds: 15, Pow: 2,
			MaxSeconds: 600, AdminLevel: 1, Show: 0,
		},
		Rep: RepSettings{
			Enabled: true, Hist: 10, TimeSeconds: 300, Num: 3,
			Ban1: 15, Ban2: 120, Ban3: 600, Alert: true, AdminLevel: 10, Show: 0,
		},
		Flood: FloodSettings{
			AdminLevel: 10, NotifyAdmins: true, Show: 0,
			Rules: []FloodRule{
				{WindowSeconds: 10,
					Bytes:    ThresholdBan{Limit: 1150, BanSeconds: 120, Pow: 3, Max: 7200},
					Messages: ThresholdBan{Limit: 5, BanSeconds: 30, Pow: 3, Max: 7200},
					Smiles:   ThresholdBan{Limit: 7, BanSeconds: 10, Pow: 3, Max: 7200},
					Mat:      ThresholdBan{Limit: 0, BanSeconds: 5, Pow: 3, Max: 7200}},
				{WindowSeconds: 30,
					Bytes:    ThresholdBan{Limit: 1350, BanSeconds: 120, Pow: 3, Max: 7200},
					Messages: ThresholdBan{Limit: 10, BanSeconds: 60, Pow: 3, Max: 7200},
					Smiles:   ThresholdBan{Limit: 14, BanSeconds: 30, Pow: 3, Max: 7200},
					Mat:      ThresholdBan{Limit: 8, BanSeconds: 1800, Pow: 3, Max: 7200}},
				{WindowSeconds: 120,
					Bytes:    ThresholdBan{Limit: 1900, BanSeconds: 120, Pow: 3, Max: 7200},
					Messages: ThresholdBan{Limit: 20, BanSeconds: 120, Pow: 3, Max: 7200},
					Smiles:   ThresholdBan{Limit: 20, BanSeconds: 120, Pow: 3, Max: 7200},
					Mat:      ThresholdBan{Limit: 9, BanSeconds: 1800, Pow: 3, Max: 7200}},
			},
		},
		Events: EventSettings{
			Enabled: true, HistorySize: 50, FocusIdle: 90, FocusInactive: 260,
			MentionFirst:  EventPref{Notify: true, Sound: true, Save: true, CooldownSeconds: 60},
			MentionRepeat: EventPref{Notify: false, Sound: false, Save: true, CooldownSeconds: 60},
			PrivateFirst:  EventPref{Notify: true, Sound: true, Save: true, CooldownSeconds: 60},
			PrivateRepeat: EventPref{Notify: false, Sound: false, Save: true, CooldownSeconds: 60},
			Join:          EventPref{CooldownSeconds: 60},
			Notice:        EventPref{CooldownSeconds: 60},
		},
	}
}

func defaultStatuses() []string {
	return []string{
		"ON-LINE", "СКУЧАЮ", "Я СВОБОДЕН", "Я СВОБОДНА", "ИЩУ ДРУГА", "ЖДУ ТЕБЯ",
		"В ПРИВАТЕ", "ЗАНЯТ(А)", "НЕ СТУЧАТЬ", "МЕНЯ НЕТ", "СКОРО УЙДУ",
		"УЛЫБАЮСЬ", "СМЕЮСЬ", "МНЕ ВЕСЕЛО", "ВСЕ ОТЛИЧНО", "I LOVE YOU",
		"BE HAPPY!", "НА 7-М НЕБЕ", "ЗЛЮСЬ", "ПЛАЧУ", "СЕРЖУСЬ", "УРА!!!",
		":-)))", ":-(((", "ХМ :-|", "ПОМОГИТЕ!", "ГДЕ Я?", "ЧТО ЭТО?",
		"КОЛБАСИТ", "РАБОТАЮ", "ПРОГРАММЛЮ", "ДЕЛАЮ УРОКИ", "ЧИТАЮ ФОРУМ",
		"КУРЮ :-P", "СПЛЮ", "СМОТРЮ ТВ", "ОТДЫХАЮ", "ПЬЮ КОФЕ", "ПЬЮ ПИВО",
		"ЗАВТРАКАЮ", "ОБЕДАЮ", "УЖИНАЮ", "НА ТЕЛЕФОНЕ", "В МАГАЗИНЕ",
		"В ШКОЛЕ", "В УНИВЕРЕ", "НА РАБОТЕ",
	}
}

func defaultRights() map[string]int {
	return map[string]int{
		"msgmaxsmile": 10, "/deop": 10,
		"music": 300,
		"/who":  100, "/pingall": 100, "viewpingall": 100, "userlist": 100,
		"alertmsg": 100, "/ignore": 100, "/unignore": 100, "/clear": 100,
		"noidlekick": 100, "admin": 100, "adminview": 100,
		"/topic": 200, "ip": 200, "viewaddban": 200, "viewkick": 200,
		"viewuserban": 200, "viewadminban": 200, "banlist": 200,
		"mute": 600, "mute_skip": 100,
		"viewprivate": 1000, "invisible": 1000,
		"addban": 300, "delban": 300, "unignore": 300, "userbase": 300,
		"usergood": 300, "/op": 310,
		"limitadm": 500, "antiban": 500, "ignore": 500,
		"delstat": 800, "/htmltopic": 900, "admin_chat": 900, "admin_list": 900,
		"useredit": 900, "usersetup": 900, "userdelete": 900,
		"usernewpass": 900, "/sop": 910,
		"nf": 100, "nw": 100, "ns": 600, "nct": 0, "ncf": 50,
		"tf": 400, "tw": 400, "ts": 600, "tct": 0, "tcf": 800,
		"bignick": 800, "bigtext": 800, "my_status": 300,
	}
}

// AccessLevel returns the value of a permission threshold, 1001 if unknown.
func (s *Settings) AccessLevel(name string) int {
	if v, ok := s.Rights[name]; ok {
		return v
	}
	return 1001
}

// HasRight reports whether access satisfies the named threshold.
func (s *Settings) HasRight(access int, name string) bool {
	return access >= s.AccessLevel(name)
}

func (s Settings) PhotoMaxFileBytes() int64 {
	return int64(s.PhotoMaxFileMB) << 20
}

func (s Settings) PhotoAlbumQuotaBytes() int64 {
	return int64(s.PhotoAlbumQuotaMB) << 20
}

func (s Settings) GraphicNickMaxFileBytes() int64 {
	return int64(s.GraphicNickMaxFileKB) << 10
}

// Normalize fixes out-of-range values after loading from disk.
func (s *Settings) Normalize() {
	if s.HistorySize < 1 {
		s.HistorySize = 1
	}
	if s.HistorySize > 1000 {
		s.HistorySize = 1000
	}
	if s.MessageRetentionDays < 0 {
		s.MessageRetentionDays = 0
	}
	if s.PingIntervalSeconds < 5 {
		s.PingIntervalSeconds = 5
	}
	if s.LeaveTimeoutSeconds < 10 {
		s.LeaveTimeoutSeconds = 10
	}
	if s.DefaultRoom == "" {
		s.DefaultRoom = "main"
	}
	if s.DefaultTheme == "" {
		s.DefaultTheme = "def"
	}
	if s.TotalIgnore == nil {
		s.TotalIgnore = []string{}
	}
	seen := map[string]bool{}
	uniq := s.TotalIgnore[:0]
	for _, n := range s.TotalIgnore {
		n = strings.ToLower(strings.TrimSpace(n))
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		uniq = append(uniq, n)
	}
	s.TotalIgnore = uniq
	if s.PasswordMinLength < 1 {
		s.PasswordMinLength = 1
	}
	if s.PasswordMinLength > 128 {
		s.PasswordMinLength = 128
	}
	if s.OnlineLimit < -1 {
		s.OnlineLimit = -1
	}
	if s.MaxConnectionsPerIP < 1 {
		s.MaxConnectionsPerIP = 1
	}
	if s.ConnectionsPerMinute < 1 {
		s.ConnectionsPerMinute = 1
	}
	if s.IPBlockSeconds < 1 {
		s.IPBlockSeconds = 1
	}
	if s.LoginMaxAttempts < 1 {
		s.LoginMaxAttempts = 1
	}
	if s.LoginWindowSeconds < 1 {
		s.LoginWindowSeconds = 1
	}
	if s.LoginBlockSeconds < 0 {
		s.LoginBlockSeconds = 0
	}
	if s.IgnoreMax < 0 {
		s.IgnoreMax = 0
	}
	if s.IgnoreTTLDays < 0 {
		s.IgnoreTTLDays = 0
	}
	if s.MsgMaxText < 1 {
		s.MsgMaxText = 1
	}
	if s.AwaySize < 0 {
		s.AwaySize = 0
	}
	if s.PhotoMaxFileMB < 1 {
		s.PhotoMaxFileMB = 25
	}
	if s.PhotoMaxFileMB > 50 {
		s.PhotoMaxFileMB = 50
	}
	if s.PhotoAlbumQuotaMB < 1 {
		s.PhotoAlbumQuotaMB = 500
	}
	if s.PhotoAlbumQuotaMB > 102400 {
		s.PhotoAlbumQuotaMB = 102400
	}
	if s.PhotoAlbumQuotaMB < s.PhotoMaxFileMB {
		s.PhotoAlbumQuotaMB = s.PhotoMaxFileMB
	}
	if s.PhotoMaxWidth < 100 {
		s.PhotoMaxWidth = 8000
	}
	if s.PhotoMaxWidth > 30000 {
		s.PhotoMaxWidth = 30000
	}
	if s.PhotoMaxHeight < 100 {
		s.PhotoMaxHeight = 8000
	}
	if s.PhotoMaxHeight > 30000 {
		s.PhotoMaxHeight = 30000
	}
	if s.PhotoPerPage < 1 {
		s.PhotoPerPage = 30
	}
	if s.PhotoPerPage > 200 {
		s.PhotoPerPage = 200
	}
	if s.GraphicNickMaxFileKB < 1 {
		s.GraphicNickMaxFileKB = 50
	}
	if s.GraphicNickMaxFileKB > 2048 {
		s.GraphicNickMaxFileKB = 2048
	}
	if s.GraphicNickMaxWidth < 16 {
		s.GraphicNickMaxWidth = 100
	}
	if s.GraphicNickMaxWidth > 2000 {
		s.GraphicNickMaxWidth = 2000
	}
	if s.GraphicNickMaxHeight < 8 {
		s.GraphicNickMaxHeight = 20
	}
	if s.GraphicNickMaxHeight > 2000 {
		s.GraphicNickMaxHeight = 2000
	}
	if s.ServiceLinks == nil {
		s.ServiceLinks = []string{}
	}
	if s.ServiceCommands == nil {
		s.ServiceCommands = []string{}
	}
	if s.ShowTime < 0 || s.ShowTime > 2 {
		s.ShowTime = 1
	}
	if s.TimeType < 0 || s.TimeType > 2 {
		s.TimeType = 0
	}
	if s.TopicTimeMinutes < 0 {
		s.TopicTimeMinutes = 0
	}
	if s.StatDays < 0 {
		s.StatDays = 0
	}
	if s.StatMonths < 0 {
		s.StatMonths = 0
	}
	if s.UserStatDays < 0 {
		s.UserStatDays = 0
	}
	if s.UserStatMonths < 0 {
		s.UserStatMonths = 0
	}
	if s.JoinHistorySize < 0 {
		s.JoinHistorySize = 0
	}
	if s.BanHistorySize < 0 {
		s.BanHistorySize = 0
	}
	if s.Rights == nil {
		s.Rights = defaultRights()
	}
	for k, v := range defaultRights() {
		if _, ok := s.Rights[k]; !ok {
			s.Rights[k] = v
		}
	}
	for k, v := range s.Rights {
		if v < 0 {
			s.Rights[k] = 0
		}
		if v > 1001 {
			s.Rights[k] = 1001
		}
	}
	if s.Caps.MinLength < 1 {
		s.Caps.MinLength = 1
	}
	if s.Caps.LongLength < 1 {
		s.Caps.LongLength = 1
	}
	if s.Caps.Pow < 1 {
		s.Caps.Pow = 1
	}
	if s.Chars.Num < 1 {
		s.Chars.Num = 1
	}
	if s.Chars.Pow < 1 {
		s.Chars.Pow = 1
	}
	if s.Rep.Hist < 1 {
		s.Rep.Hist = 1
	}
	if s.Rep.Num < 1 {
		s.Rep.Num = 1
	}
	if s.Rep.TimeSeconds < 1 {
		s.Rep.TimeSeconds = 1
	}
	for i := range s.Flood.Rules {
		r := &s.Flood.Rules[i]
		if r.WindowSeconds < 1 {
			r.WindowSeconds = 1
		}
		for _, tb := range []*ThresholdBan{&r.Bytes, &r.Messages, &r.Smiles, &r.Mat} {
			if tb.Pow < 1 {
				tb.Pow = 1
			}
			if tb.Limit < 0 {
				tb.Limit = 0
			}
		}
	}
}

// RegModes / mode names used in templates and messages.
func ModeName(mode int) string {
	switch mode {
	case ModeEveryone:
		return "все"
	case ModeAuthed:
		return "авторизованные"
	case ModeGood:
		return "проверенные"
	case ModeApproved:
		return "одобренные"
	case ModeAdmins:
		return "администраторы"
	}
	return "неизвестно"
}

// ParseModesCompat turns legacy string numbers into ints.
func ParseModesCompat(v string) int {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	n := 0
	for _, c := range v {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int(c-'0')
	}
	return n
}
