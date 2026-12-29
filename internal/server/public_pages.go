package server

import (
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"time"

	"chat.php.spb/internal/domain"
	"chat.php.spb/internal/store"
)

const peoplePageSize = 30

type publicPeopleRow struct {
	ID        int64
	Nick      string
	Name      string
	URL       string
	Online    bool
	CreatedAt int64
}

type publicProfileView struct {
	ID          int64
	Nick        string
	Online      bool
	CreatedAt   int64
	LastLoginAt int64
	Profile     domain.Profile
	SexLabel    string
	HasProfile  bool
}

type myMessageRow struct {
	TimeText  string
	Room      string
	KindLabel string
	HTML      template.HTML
}

func (s *Server) onlineNickSet() map[string]bool {
	set := map[string]bool{}
	if s.hub == nil {
		return set
	}
	for _, u := range s.hub.OnlineSnapshot() {
		if !u.Lost {
			set[strings.ToLower(u.Nick)] = true
		}
	}
	return set
}

func sexLabel(sex int) string {
	switch sex {
	case 1:
		return "мужской"
	case 2:
		return "женский"
	default:
		return ""
	}
}

func (s *Server) handlePeople(w http.ResponseWriter, r *http.Request) {
	query := clipRunes(strings.TrimSpace(r.URL.Query().Get("q")), 64)
	page := parseAdminPage(r)
	offset := (page - 1) * peoplePageSize

	users, total, err := s.st.ListUsers(r.Context(), query, offset, peoplePageSize)
	if err != nil {
		s.log.Warn("list people", "err", err)
		s.renderMessage(w, r, http.StatusInternalServerError, "Ошибка",
			"Не удалось загрузить список пользователей.")
		return
	}
	pages := adminPageCount(total, peoplePageSize)
	if total > 0 && page > pages {
		page = pages
		offset = (page - 1) * peoplePageSize
		users, total, err = s.st.ListUsers(r.Context(), query, offset, peoplePageSize)
		if err != nil {
			s.log.Warn("list people", "err", err)
			s.renderMessage(w, r, http.StatusInternalServerError, "Ошибка",
				"Не удалось загрузить список пользователей.")
			return
		}
	}

	online := s.onlineNickSet()
	rows := make([]publicPeopleRow, 0, len(users))
	for _, u := range users {
		profile := domain.LoadProfile(u.ProfileJSON)
		rows = append(rows, publicPeopleRow{
			ID: u.ID, Nick: u.Nick, Name: profile.Name,
			URL:       "/user?nick=" + url.QueryEscape(u.Nick),
			Online:    online[strings.ToLower(u.Nick)],
			CreatedAt: u.CreatedAt,
		})
	}
	s.render(w, r, http.StatusOK, "people", map[string]any{
		"Title": "Люди",
		"Users": rows,
		"Total": total,
		"Query": query,
		"Pager": newAdminPager("/people", query, page, peoplePageSize, total),
	})
}

func (s *Server) handlePublicProfile(w http.ResponseWriter, r *http.Request) {
	nick := strings.TrimSpace(r.URL.Query().Get("nick"))
	if nick == "" || len([]rune(nick)) > 64 {
		s.renderMessage(w, r, http.StatusBadRequest, "Анкета", "Ник не указан.")
		return
	}
	user, err := s.st.GetUserByNick(r.Context(), nick)
	if errors.Is(err, store.ErrNotFound) {
		s.renderMessage(w, r, http.StatusNotFound, "Анкета", "Пользователь не найден.")
		return
	}
	if err != nil {
		s.log.Warn("load public profile", "nick", nick, "err", err)
		s.renderMessage(w, r, http.StatusInternalServerError, "Ошибка", "Не удалось загрузить анкету.")
		return
	}
	profile := domain.LoadProfile(user.ProfileJSON)
	hasProfile := profile.Name != "" || profile.BirthYear != 0 || profile.Sex != 0 ||
		profile.Location != "" || profile.PublicEmail != "" || profile.ICQ != "" ||
		profile.URL != "" || profile.Eye != "" || profile.Hair != "" ||
		profile.Height != "" || profile.About != ""
	online := s.onlineNickSet()[strings.ToLower(user.Nick)]
	s.recordProfileView(r.Context(), r, user.ID)
	photos, err := s.st.ListProfilePhotosByUser(r.Context(), user.ID)
	if err != nil {
		s.log.Warn("list public profile photos", "err", err)
	}
	viewers, totalViews, uniqueViewers := s.loadProfileViews(r.Context(), user.ID)
	viewer := currentUser(r)
	var marriage *store.Marriage
	marriagePartner := ""
	if m, err := s.st.ActiveMarriageForUser(r.Context(), user.ID); err == nil {
		marriage = m
		marriagePartner = marriagePartnerNick(m, user.ID)
	} else if !errors.Is(err, store.ErrNotFound) {
		s.log.Warn("load public profile marriage", "err", err)
	}
	s.render(w, r, http.StatusOK, "user", map[string]any{
		"Title": "Анкета: " + user.Nick,
		"Target": publicProfileView{
			ID: user.ID, Nick: user.Nick, Online: online,
			CreatedAt: user.CreatedAt, LastLoginAt: user.LastLoginAt,
			Profile: profile, SexLabel: sexLabel(profile.Sex), HasProfile: hasProfile,
		},
		"Photos":             profilePhotoViews(photos),
		"PhotoTarget":        photoTargetFromUser(user),
		"CanUploadPhotos":    s.canUploadPhotoFor(viewer, user.ID),
		"ProfileViewers":     viewers,
		"ProfileViewsTotal":  totalViews,
		"ProfileViewsUnique": uniqueViewers,
		"Marriage":           marriage,
		"MarriagePartner":    marriagePartner,
	})
}

func (s *Server) handleMyMessages(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	rs := currentSession(r)
	if user == nil && (rs == nil || rs.Sess.Auth || strings.TrimSpace(rs.Sess.Nick) == "") {
		s.redirectWithFlash(w, r, "/", "error", "Сначала войдите в чат.")
		return
	}

	var uid *int64
	nick := ""
	if user != nil {
		id := user.ID
		uid = &id
		nick = user.Nick
	} else {
		nick = strings.TrimSpace(rs.Sess.Nick)
	}
	msgs, err := s.st.UserMessages(r.Context(), uid, nick, 50)
	if err != nil {
		s.log.Warn("load user messages", "err", err)
		s.renderMessage(w, r, http.StatusInternalServerError, "Ошибка",
			"Не удалось загрузить историю сообщений.")
		return
	}
	rows := make([]myMessageRow, 0, len(msgs))
	for _, m := range msgs {
		var meta struct {
			HTML string `json:"html"`
		}
		_ = json.Unmarshal([]byte(m.MetaJSON), &meta)
		body := template.HTML(template.HTMLEscapeString(m.Text))
		if meta.HTML != "" {
			body = template.HTML(meta.HTML)
		}
		label := m.Kind
		switch m.Kind {
		case "public":
			label = "Сообщение"
		case "action":
			label = "Действие"
		case "big":
			label = "Крупное"
		}
		rows = append(rows, myMessageRow{
			TimeText:  time.Unix(m.CreatedAt, 0).Format("02.01.2006 15:04"),
			Room:      m.Room,
			KindLabel: label,
			HTML:      body,
		})
	}
	s.render(w, r, http.StatusOK, "my_messages", map[string]any{
		"Title":    "Мои сообщения",
		"Messages": rows,
	})
}
