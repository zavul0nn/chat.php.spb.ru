package server

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"chat.php.spb/internal/store"
)

const (
	musicPendingLimit = 10
	musicMaxUpload    = 50 << 20
)

type musicSectionDTO struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type musicTrackDTO struct {
	ID        int64  `json:"id"`
	SectionID *int64 `json:"section_id"`
	Section   string `json:"section"`
	Title     string `json:"title"`
	Artist    string `json:"artist"`
	Size      int64  `json:"size"`
	CreatedAt int64  `json:"created_at"`
	Requested bool   `json:"requested"`
}

type musicPlayRequestDTO struct {
	ID        int64  `json:"id"`
	Nick      string `json:"nick"`
	TrackID   int64  `json:"track_id"`
	Title     string `json:"title"`
	Artist    string `json:"artist"`
	Section   string `json:"section"`
	CreatedAt int64  `json:"created_at"`
}

type musicSuggestionDTO struct {
	ID        int64  `json:"id"`
	Nick      string `json:"nick"`
	Title     string `json:"title"`
	Artist    string `json:"artist"`
	URL       string `json:"url"`
	CreatedAt int64  `json:"created_at"`
}

type musicLibraryResponse struct {
	CanManage     bool                  `json:"can_manage"`
	PlayLimit     int                   `json:"play_limit"`
	AddLimit      int                   `json:"add_limit"`
	MyPendingPlay int                   `json:"my_pending_play"`
	MyPendingAdd  int                   `json:"my_pending_add"`
	MyPendingIDs  []int64               `json:"my_pending_tracks"`
	Sections      []musicSectionDTO     `json:"sections"`
	Tracks        []musicTrackDTO       `json:"tracks"`
	Requests      []musicPlayRequestDTO `json:"requests"`
	Suggestions   []musicSuggestionDTO  `json:"suggestions"`
}

func writeMusicError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"error": message})
}

func (s *Server) musicCanManage(user *store.User) bool {
	if user == nil {
		return false
	}
	return s.userAccess(user) >= s.set.Get().AccessLevel("music")
}

func (s *Server) musicMember(w http.ResponseWriter, r *http.Request) (*store.User, *reqSession, bool) {
	rs := currentSession(r)
	user := currentUser(r)
	if rs == nil || (user == nil && (rs.Sess.Auth || strings.TrimSpace(rs.Sess.Nick) == "")) {
		writeMusicError(w, http.StatusForbidden, "Сначала войдите в чат.")
		return nil, nil, false
	}
	return user, rs, true
}

func (s *Server) musicManager(w http.ResponseWriter, r *http.Request) (*store.User, *reqSession, bool) {
	user, rs, ok := s.musicMember(w, r)
	if !ok {
		return nil, nil, false
	}
	if !s.musicCanManage(user) {
		writeMusicError(w, http.StatusForbidden, "Недостаточно прав для управления музыкой.")
		return nil, nil, false
	}
	return user, rs, true
}

func musicOwner(user *store.User, rs *reqSession) (*int64, string, string) {
	if user != nil {
		id := user.ID
		return &id, rs.Sess.ID, user.Nick
	}
	return nil, rs.Sess.ID, strings.TrimSpace(rs.Sess.Nick)
}

func (s *Server) musicDir() string {
	db := strings.TrimSpace(s.cfg.Database)
	if db == "" || db == ":memory:" {
		return filepath.Join("data", "music")
	}
	return filepath.Join(filepath.Dir(db), "music")
}

func (s *Server) musicTrackFile(track *store.MusicTrack) string {
	return filepath.Join(s.musicDir(), filepath.Base(track.Filename))
}

func musicTrackDTOFromStore(track store.MusicTrack, requested bool) musicTrackDTO {
	return musicTrackDTO{
		ID:        track.ID,
		SectionID: track.SectionID,
		Section:   track.SectionName,
		Title:     track.Title,
		Artist:    track.Artist,
		Size:      track.Size,
		CreatedAt: track.CreatedAt,
		Requested: requested,
	}
}

func (s *Server) handleMusicLibrary(w http.ResponseWriter, r *http.Request) {
	user, rs, ok := s.musicMember(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	canManage := s.musicCanManage(user)
	userID, sessionID, _ := musicOwner(user, rs)

	sections, err := s.st.ListMusicSections(ctx)
	if err != nil {
		s.log.Warn("music sections", "err", err)
		writeMusicError(w, http.StatusInternalServerError, "Не удалось загрузить разделы.")
		return
	}
	tracks, err := s.st.ListMusicTracks(ctx, false)
	if err != nil {
		s.log.Warn("music tracks", "err", err)
		writeMusicError(w, http.StatusInternalServerError, "Не удалось загрузить библиотеку.")
		return
	}
	myTrackIDs, err := s.st.PendingMusicPlayTrackIDs(ctx, userID, sessionID)
	if err != nil {
		s.log.Warn("music pending tracks", "err", err)
		writeMusicError(w, http.StatusInternalServerError, "Не удалось загрузить заказы.")
		return
	}
	pendingPlay, err := s.st.CountPendingMusicRequests(ctx, "play", userID, sessionID)
	if err != nil {
		s.log.Warn("music pending play count", "err", err)
		writeMusicError(w, http.StatusInternalServerError, "Не удалось загрузить заказы.")
		return
	}
	pendingAdd, err := s.st.CountPendingMusicRequests(ctx, "add", userID, sessionID)
	if err != nil {
		s.log.Warn("music pending add count", "err", err)
		writeMusicError(w, http.StatusInternalServerError, "Не удалось загрузить заявки.")
		return
	}
	pendingSet := make(map[int64]bool, len(myTrackIDs))
	for _, id := range myTrackIDs {
		pendingSet[id] = true
	}
	response := musicLibraryResponse{
		CanManage:     canManage,
		PlayLimit:     musicPendingLimit,
		AddLimit:      musicPendingLimit,
		MyPendingPlay: pendingPlay,
		MyPendingAdd:  pendingAdd,
		MyPendingIDs:  append([]int64{}, myTrackIDs...),
		Sections:      make([]musicSectionDTO, 0, len(sections)),
		Tracks:        make([]musicTrackDTO, 0, len(tracks)),
		Requests:      []musicPlayRequestDTO{},
		Suggestions:   []musicSuggestionDTO{},
	}
	for _, section := range sections {
		response.Sections = append(response.Sections, musicSectionDTO{ID: section.ID, Name: section.Name})
	}
	for _, track := range tracks {
		response.Tracks = append(response.Tracks, musicTrackDTOFromStore(track, pendingSet[track.ID]))
	}
	if canManage {
		playRequests, err := s.st.ListPendingMusicRequests(ctx, "play", 0)
		if err != nil {
			s.log.Warn("music play requests", "err", err)
			writeMusicError(w, http.StatusInternalServerError, "Не удалось загрузить очередь заказов.")
			return
		}
		suggestions, err := s.st.ListPendingMusicRequests(ctx, "add", 0)
		if err != nil {
			s.log.Warn("music add requests", "err", err)
			writeMusicError(w, http.StatusInternalServerError, "Не удалось загрузить заявки на добавление.")
			return
		}
		for _, request := range playRequests {
			dto := musicPlayRequestDTO{
				ID: request.ID, Nick: request.Nick, Title: request.TrackTitle,
				Artist: request.TrackArtist, Section: request.TrackSection,
				CreatedAt: request.CreatedAt,
			}
			if request.TrackID != nil {
				dto.TrackID = *request.TrackID
			}
			response.Requests = append(response.Requests, dto)
		}
		for _, suggestion := range suggestions {
			response.Suggestions = append(response.Suggestions, musicSuggestionDTO{
				ID: suggestion.ID, Nick: suggestion.Nick, Title: suggestion.Title,
				Artist: suggestion.Artist, URL: suggestion.URL,
				CreatedAt: suggestion.CreatedAt,
			})
		}
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleMusicTrackRequest(w http.ResponseWriter, r *http.Request) {
	user, rs, ok := s.musicMember(w, r)
	if !ok {
		return
	}
	id, err := parseMusicID(r.PathValue("id"))
	if err != nil {
		writeMusicError(w, http.StatusBadRequest, "Некорректный трек.")
		return
	}
	track, err := s.st.GetMusicTrack(r.Context(), id)
	if err != nil || !track.Active {
		if !errors.Is(err, store.ErrNotFound) {
			s.log.Warn("music request track", "err", err)
		}
		writeMusicError(w, http.StatusNotFound, "Трек не найден.")
		return
	}
	userID, sessionID, nick := musicOwner(user, rs)
	pendingIDs, err := s.st.PendingMusicPlayTrackIDs(r.Context(), userID, sessionID)
	if err != nil {
		s.log.Warn("music request pending", "err", err)
		writeMusicError(w, http.StatusInternalServerError, "Не удалось проверить заказы.")
		return
	}
	for _, pendingID := range pendingIDs {
		if pendingID == track.ID {
			writeMusicError(w, http.StatusConflict, "Этот трек уже заказан.")
			return
		}
	}
	count, err := s.st.CountPendingMusicRequests(r.Context(), "play", userID, sessionID)
	if err != nil {
		s.log.Warn("music request count", "err", err)
		writeMusicError(w, http.StatusInternalServerError, "Не удалось проверить очередь.")
		return
	}
	if count >= musicPendingLimit {
		writeMusicError(w, http.StatusConflict, "В очереди уже 10 ваших заказов. Дождитесь, пока админ их обработает.")
		return
	}
	request := &store.MusicRequest{
		Kind: "play", TrackID: &track.ID, UserID: userID, SessionID: sessionID,
		Nick: nick, Status: "pending",
	}
	if err := s.st.CreateMusicRequest(r.Context(), request); err != nil {
		s.log.Warn("create music request", "err", err)
		writeMusicError(w, http.StatusInternalServerError, "Не удалось создать заказ.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "pending": count + 1})
}

func validMusicURL(raw string) bool {
	if raw == "" || runeLen(raw) > 1000 {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func (s *Server) handleMusicSuggest(w http.ResponseWriter, r *http.Request) {
	user, rs, ok := s.musicMember(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	title := strings.TrimSpace(r.PostFormValue("title"))
	artist := strings.TrimSpace(r.PostFormValue("artist"))
	link := strings.TrimSpace(r.PostFormValue("url"))
	if title == "" || runeLen(title) > 200 {
		writeMusicError(w, http.StatusBadRequest, "Укажите название песни (до 200 символов).")
		return
	}
	if runeLen(artist) > 200 {
		writeMusicError(w, http.StatusBadRequest, "Исполнитель длиннее 200 символов.")
		return
	}
	if !validMusicURL(link) {
		writeMusicError(w, http.StatusBadRequest, "Укажите ссылку http/https, где можно скачать песню.")
		return
	}
	userID, sessionID, nick := musicOwner(user, rs)
	count, err := s.st.CountPendingMusicRequests(r.Context(), "add", userID, sessionID)
	if err != nil {
		s.log.Warn("music suggestion count", "err", err)
		writeMusicError(w, http.StatusInternalServerError, "Не удалось проверить заявки.")
		return
	}
	if count >= musicPendingLimit {
		writeMusicError(w, http.StatusConflict, "У вас уже 10 активных заявок на добавление.")
		return
	}
	request := &store.MusicRequest{
		Kind: "add", UserID: userID, SessionID: sessionID, Nick: nick,
		Title: title, Artist: artist, URL: link, Status: "pending",
	}
	if err := s.st.CreateMusicRequest(r.Context(), request); err != nil {
		s.log.Warn("create music add request", "err", err)
		writeMusicError(w, http.StatusInternalServerError, "Не удалось отправить заявку.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "pending": count + 1})
}

func (s *Server) publishMusicTrack(w http.ResponseWriter, r *http.Request, admin *store.User, track *store.MusicTrack) bool {
	if !track.Active {
		writeMusicError(w, http.StatusConflict, "Трек убран из библиотеки.")
		return false
	}
	if err := s.hub.PublishMusic(r.Context(), admin, track); err != nil {
		s.log.Error("publish music", "track", track.ID, "err", err)
		writeMusicError(w, http.StatusInternalServerError, "Не удалось отправить песню в чат.")
		return false
	}
	if err := s.st.MarkMusicPlayRequestsPlayed(r.Context(), track.ID, admin.Nick); err != nil {
		s.log.Warn("mark music requests played", "track", track.ID, "err", err)
	}
	return true
}

func (s *Server) handleMusicPlayTrack(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.musicManager(w, r)
	if !ok {
		return
	}
	id, err := parseMusicID(r.PathValue("id"))
	if err != nil {
		writeMusicError(w, http.StatusBadRequest, "Некорректный трек.")
		return
	}
	track, err := s.st.GetMusicTrack(r.Context(), id)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			s.log.Warn("music play track", "err", err)
		}
		writeMusicError(w, http.StatusNotFound, "Трек не найден.")
		return
	}
	if !s.publishMusicTrack(w, r, admin, track) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMusicPlayRequest(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.musicManager(w, r)
	if !ok {
		return
	}
	id, err := parseMusicID(r.PathValue("id"))
	if err != nil {
		writeMusicError(w, http.StatusBadRequest, "Некорректная заявка.")
		return
	}
	request, err := s.st.GetMusicRequest(r.Context(), id)
	if err != nil || request.Kind != "play" || request.Status != "pending" || request.TrackID == nil {
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			s.log.Warn("music play request lookup", "err", err)
		}
		writeMusicError(w, http.StatusNotFound, "Заявка не найдена.")
		return
	}
	track, err := s.st.GetMusicTrack(r.Context(), *request.TrackID)
	if err != nil {
		writeMusicError(w, http.StatusNotFound, "Трек не найден в библиотеке.")
		return
	}
	if !s.publishMusicTrack(w, r, admin, track) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) musicSetRequestStatus(w http.ResponseWriter, r *http.Request, kind, status string) {
	admin, _, ok := s.musicManager(w, r)
	if !ok {
		return
	}
	id, err := parseMusicID(r.PathValue("id"))
	if err != nil {
		writeMusicError(w, http.StatusBadRequest, "Некорректная заявка.")
		return
	}
	request, err := s.st.GetMusicRequest(r.Context(), id)
	if err != nil || request.Kind != kind || request.Status != "pending" {
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			s.log.Warn("music request lookup", "err", err)
		}
		writeMusicError(w, http.StatusNotFound, "Заявка не найдена.")
		return
	}
	if err := s.st.SetMusicRequestStatus(r.Context(), request.ID, status, admin.Nick); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeMusicError(w, http.StatusNotFound, "Заявка уже обработана.")
			return
		}
		s.log.Warn("music request status", "err", err)
		writeMusicError(w, http.StatusInternalServerError, "Не удалось обновить заявку.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMusicRejectRequest(w http.ResponseWriter, r *http.Request) {
	s.musicSetRequestStatus(w, r, "play", "rejected")
}

func (s *Server) handleMusicFulfillSuggestion(w http.ResponseWriter, r *http.Request) {
	s.musicSetRequestStatus(w, r, "add", "fulfilled")
}

func (s *Server) handleMusicRejectSuggestion(w http.ResponseWriter, r *http.Request) {
	s.musicSetRequestStatus(w, r, "add", "rejected")
}

func (s *Server) handleMusicTrackDelete(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.musicManager(w, r)
	if !ok {
		return
	}
	id, err := parseMusicID(r.PathValue("id"))
	if err != nil {
		writeMusicError(w, http.StatusBadRequest, "Некорректный трек.")
		return
	}
	if err := s.st.DeactivateMusicTrack(r.Context(), id, admin.Nick); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeMusicError(w, http.StatusNotFound, "Трек не найден.")
			return
		}
		s.log.Warn("music track delete", "err", err)
		writeMusicError(w, http.StatusInternalServerError, "Не удалось убрать трек.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMusicTrackUpdate(w http.ResponseWriter, r *http.Request) {
	_, _, ok := s.musicManager(w, r)
	if !ok {
		return
	}
	id, err := parseMusicID(r.PathValue("id"))
	if err != nil {
		writeMusicError(w, http.StatusBadRequest, "Некорректный трек.")
		return
	}
	track, err := s.st.GetMusicTrack(r.Context(), id)
	if err != nil || !track.Active {
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			s.log.Warn("music track update lookup", "err", err)
		}
		writeMusicError(w, http.StatusNotFound, "Трек не найден.")
		return
	}
	_ = r.ParseForm()
	title := strings.TrimSpace(r.PostFormValue("title"))
	artist := strings.TrimSpace(r.PostFormValue("artist"))
	if title == "" || runeLen(title) > 200 {
		writeMusicError(w, http.StatusBadRequest, "Укажите название трека (до 200 символов).")
		return
	}
	if runeLen(artist) > 200 {
		writeMusicError(w, http.StatusBadRequest, "Исполнитель длиннее 200 символов.")
		return
	}
	var sectionID *int64
	if rawSection := strings.TrimSpace(r.PostFormValue("section_id")); rawSection != "" && rawSection != "0" {
		section, err := parseMusicID(rawSection)
		if err != nil {
			writeMusicError(w, http.StatusBadRequest, "Некорректный раздел.")
			return
		}
		if _, err := s.st.GetMusicSection(r.Context(), section); err != nil {
			writeMusicError(w, http.StatusBadRequest, "Раздел не найден.")
			return
		}
		sectionID = &section
	}
	track.Title = title
	track.Artist = artist
	track.SectionID = sectionID
	if err := s.st.UpdateMusicTrack(r.Context(), track); err != nil {
		s.log.Warn("music track update", "err", err)
		writeMusicError(w, http.StatusInternalServerError, "Не удалось изменить трек.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMusicSectionCreate(w http.ResponseWriter, r *http.Request) {
	_, _, ok := s.musicManager(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	name := strings.TrimSpace(r.PostFormValue("name"))
	if name == "" || runeLen(name) > 80 {
		writeMusicError(w, http.StatusBadRequest, "Название раздела должно быть от 1 до 80 символов.")
		return
	}
	section, err := s.st.CreateMusicSection(r.Context(), name)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			writeMusicError(w, http.StatusConflict, "Раздел с таким названием уже есть.")
			return
		}
		s.log.Warn("music section create", "err", err)
		writeMusicError(w, http.StatusInternalServerError, "Не удалось создать раздел.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "section": musicSectionDTO{ID: section.ID, Name: section.Name}})
}

func (s *Server) handleMusicSectionRename(w http.ResponseWriter, r *http.Request) {
	_, _, ok := s.musicManager(w, r)
	if !ok {
		return
	}
	id, err := parseMusicID(r.PathValue("id"))
	if err != nil {
		writeMusicError(w, http.StatusBadRequest, "Некорректный раздел.")
		return
	}
	_ = r.ParseForm()
	name := strings.TrimSpace(r.PostFormValue("name"))
	if name == "" || runeLen(name) > 80 {
		writeMusicError(w, http.StatusBadRequest, "Название раздела должно быть от 1 до 80 символов.")
		return
	}
	if err := s.st.RenameMusicSection(r.Context(), id, name); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeMusicError(w, http.StatusNotFound, "Раздел не найден.")
			return
		}
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			writeMusicError(w, http.StatusConflict, "Раздел с таким названием уже есть.")
			return
		}
		s.log.Warn("music section rename", "err", err)
		writeMusicError(w, http.StatusInternalServerError, "Не удалось переименовать раздел.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMusicSectionDelete(w http.ResponseWriter, r *http.Request) {
	_, _, ok := s.musicManager(w, r)
	if !ok {
		return
	}
	id, err := parseMusicID(r.PathValue("id"))
	if err != nil {
		writeMusicError(w, http.StatusBadRequest, "Некорректный раздел.")
		return
	}
	if err := s.st.DeleteMusicSection(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeMusicError(w, http.StatusNotFound, "Раздел не найден.")
			return
		}
		s.log.Warn("music section delete", "err", err)
		writeMusicError(w, http.StatusInternalServerError, "Не удалось удалить раздел.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func parseMusicID(raw string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid id")
	}
	return id, nil
}

func musicFileExtension(name string) string {
	return strings.ToLower(filepath.Ext(strings.TrimSpace(name)))
}

func musicMagicOK(ext string, head []byte) bool {
	switch ext {
	case ".mp3":
		if len(head) >= 3 && string(head[:3]) == "ID3" {
			return true
		}
		return len(head) >= 2 && head[0] == 0xff && head[1]&0xe0 == 0xe0
	case ".ogg":
		return len(head) >= 4 && string(head[:4]) == "OggS"
	case ".wav":
		return len(head) >= 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WAVE"
	case ".m4a":
		return len(head) >= 8 && string(head[4:8]) == "ftyp"
	default:
		return false
	}
}

func musicMIMEForExt(ext string) string {
	switch ext {
	case ".mp3":
		return "audio/mpeg"
	case ".ogg":
		return "audio/ogg"
	case ".m4a":
		return "audio/mp4"
	case ".wav":
		return "audio/wav"
	default:
		return "application/octet-stream"
	}
}

func randomMusicFilename(ext string) (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]) + ext, nil
}

func (s *Server) handleMusicUpload(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.musicManager(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, musicMaxUpload+(2<<20))
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeMusicError(w, http.StatusRequestEntityTooLarge, "Файл больше 50 МБ.")
			return
		}
		writeMusicError(w, http.StatusBadRequest, "Не удалось разобрать форму загрузки.")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	title := strings.TrimSpace(r.FormValue("title"))
	artist := strings.TrimSpace(r.FormValue("artist"))
	if title == "" || runeLen(title) > 200 {
		writeMusicError(w, http.StatusBadRequest, "Укажите название трека (до 200 символов).")
		return
	}
	if runeLen(artist) > 200 {
		writeMusicError(w, http.StatusBadRequest, "Исполнитель длиннее 200 символов.")
		return
	}
	var sectionID *int64
	if rawSection := strings.TrimSpace(r.FormValue("section_id")); rawSection != "" && rawSection != "0" {
		id, err := parseMusicID(rawSection)
		if err != nil {
			writeMusicError(w, http.StatusBadRequest, "Некорректный раздел.")
			return
		}
		if _, err := s.st.GetMusicSection(r.Context(), id); err != nil {
			writeMusicError(w, http.StatusBadRequest, "Раздел не найден.")
			return
		}
		sectionID = &id
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeMusicError(w, http.StatusBadRequest, "Выберите файл трека.")
		return
	}
	defer file.Close()
	ext := musicFileExtension(header.Filename)
	switch ext {
	case ".mp3", ".ogg", ".m4a", ".wav":
	default:
		writeMusicError(w, http.StatusBadRequest, "Можно загружать только mp3, ogg, m4a или wav.")
		return
	}
	if header.Size <= 0 || header.Size > musicMaxUpload {
		writeMusicError(w, http.StatusRequestEntityTooLarge, "Файл должен быть не больше 50 МБ.")
		return
	}
	head := make([]byte, 16)
	n, err := io.ReadFull(file, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		writeMusicError(w, http.StatusBadRequest, "Не удалось прочитать файл.")
		return
	}
	if !musicMagicOK(ext, head[:n]) {
		writeMusicError(w, http.StatusBadRequest, "Содержимое файла не похоже на выбранный аудиоформат.")
		return
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		writeMusicError(w, http.StatusInternalServerError, "Не удалось подготовить файл.")
		return
	}
	dir := s.musicDir()
	if err := os.MkdirAll(dir, 0o750); err != nil {
		s.log.Error("music mkdir", "dir", dir, "err", err)
		writeMusicError(w, http.StatusInternalServerError, "Не удалось создать каталог музыки.")
		return
	}
	filename, err := randomMusicFilename(ext)
	if err != nil {
		s.log.Error("music filename", "err", err)
		writeMusicError(w, http.StatusInternalServerError, "Не удалось подготовить файл.")
		return
	}
	finalPath := filepath.Join(dir, filename)
	dst, err := os.OpenFile(finalPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		s.log.Error("music create file", "path", finalPath, "err", err)
		writeMusicError(w, http.StatusInternalServerError, "Не удалось сохранить файл.")
		return
	}
	written, copyErr := io.Copy(dst, io.LimitReader(file, musicMaxUpload+1))
	closeErr := dst.Close()
	if copyErr != nil || closeErr != nil || written > musicMaxUpload {
		_ = os.Remove(finalPath)
		writeMusicError(w, http.StatusBadRequest, "Не удалось сохранить файл (максимум 50 МБ).")
		return
	}
	adminID := admin.ID
	track := &store.MusicTrack{
		SectionID: sectionID, Title: title, Artist: artist,
		Filename: filename, OriginalName: filepath.Base(header.Filename),
		MIME: musicMIMEForExt(ext), Size: written, UploadedBy: &adminID,
		UploadedNick: admin.Nick, Active: true,
	}
	if err := s.st.CreateMusicTrack(r.Context(), track); err != nil {
		_ = os.Remove(finalPath)
		s.log.Error("music track create", "err", err)
		writeMusicError(w, http.StatusInternalServerError, "Не удалось добавить трек в библиотеку.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "track": musicTrackDTOFromStore(*track, false)})
}

func (s *Server) handleMusicAudio(w http.ResponseWriter, r *http.Request) {
	rs := currentSession(r)
	user := currentUser(r)
	if rs == nil || (user == nil && (rs.Sess.Auth || strings.TrimSpace(rs.Sess.Nick) == "")) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	id, err := parseMusicID(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	track, err := s.st.GetMusicTrack(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	file, err := os.Open(s.musicTrackFile(track))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if track.MIME != "" {
		w.Header().Set("Content-Type", track.MIME)
	}
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, r, track.OriginalName, info.ModTime(), file)
}
