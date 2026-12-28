package server

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"chat.php.spb/internal/chat"
	"chat.php.spb/internal/store"
)

const (
	graphicNickAdminAccess = 1000
)

func graphicNickTargetURL(nick string) string {
	if strings.TrimSpace(nick) == "" {
		return "/graphic-nick"
	}
	return "/graphic-nick?nick=" + url.QueryEscape(nick)
}

func (s *Server) handleGraphicNick(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		s.redirectWithFlash(w, r, "/", "error", "Войдите, чтобы настроить графический ник.")
		return
	}
	admin := s.userAccess(user) >= graphicNickAdminAccess
	cfg := s.set.Get()
	target := user
	targetNick := strings.TrimSpace(r.URL.Query().Get("nick"))
	if targetNick != "" && !strings.EqualFold(targetNick, user.Nick) {
		if !admin {
			s.redirectWithFlash(w, r, "/graphic-nick", "error", "Нет прав менять чужой графический ник.")
			return
		}
		got, err := s.st.GetUserByNick(r.Context(), targetNick)
		if errors.Is(err, store.ErrNotFound) {
			s.redirectWithFlash(w, r, "/graphic-nick", "error", "Пользователь не найден.")
			return
		}
		if err != nil {
			s.log.Warn("graphic nick target", "nick", targetNick, "err", err)
			s.redirectWithFlash(w, r, "/graphic-nick", "error", "Не удалось найти пользователя.")
			return
		}
		target = got
	}
	current, err := s.st.GetGraphicNick(r.Context(), target.ID)
	if errors.Is(err, store.ErrNotFound) {
		current = nil
	} else if err != nil {
		s.log.Warn("load graphic nick", "user", target.ID, "err", err)
		s.redirectWithFlash(w, r, "/graphic-nick", "error", "Не удалось загрузить графический ник.")
		return
	}
	data := map[string]any{
		"Title":      "Графический ник",
		"Target":     target,
		"TargetNick": target.Nick,
		"TargetURL":  graphicNickTargetURL(target.Nick),
		"Current":    current,
		"IsAdmin":    admin,
		"MaxFileKB":  cfg.GraphicNickMaxFileKB,
		"MaxWidth":   cfg.GraphicNickMaxWidth,
		"MaxHeight":  cfg.GraphicNickMaxHeight,
	}
	if current != nil {
		data["CurrentURL"] = chat.GraphicNickURL(target.ID, current.UpdatedAt)
	}
	if admin {
		nicks, err := s.st.ListGraphicNicks(r.Context())
		if err != nil {
			s.log.Warn("list graphic nicks", "err", err)
		}
		data["GraphicNicks"] = nicks
	}
	s.render(w, r, http.StatusOK, "graphic_nick", data)
}

func (s *Server) handleGraphicNickPost(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		s.redirectWithFlash(w, r, "/", "error", "Войдите, чтобы настроить графический ник.")
		return
	}
	admin := s.userAccess(user) >= graphicNickAdminAccess
	cfg := s.set.Get()
	r.Body = http.MaxBytesReader(w, r.Body, cfg.GraphicNickMaxFileBytes()+(1<<20))
	if err := r.ParseMultipartForm(2 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			s.redirectWithFlash(w, r, "/graphic-nick", "error",
				fmt.Sprintf("Файл больше %d КБ.", cfg.GraphicNickMaxFileKB))
			return
		}
		s.redirectWithFlash(w, r, "/graphic-nick", "error", "Не удалось разобрать форму загрузки.")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	target := user
	targetNick := strings.TrimSpace(r.FormValue("nick"))
	if targetNick != "" && !strings.EqualFold(targetNick, user.Nick) {
		if !admin {
			s.redirectWithFlash(w, r, "/graphic-nick", "error", "Нет прав менять чужой графический ник.")
			return
		}
		got, err := s.st.GetUserByNick(r.Context(), targetNick)
		if errors.Is(err, store.ErrNotFound) {
			s.redirectWithFlash(w, r, "/graphic-nick", "error", "Пользователь не найден.")
			return
		}
		if err != nil {
			s.log.Warn("graphic nick upload target", "nick", targetNick, "err", err)
			s.redirectWithFlash(w, r, "/graphic-nick", "error", "Не удалось найти пользователя.")
			return
		}
		target = got
	}
	action := strings.TrimSpace(r.FormValue("action"))
	old, oldErr := s.st.GetGraphicNick(r.Context(), target.ID)
	if oldErr != nil && !errors.Is(oldErr, store.ErrNotFound) {
		s.log.Warn("load old graphic nick", "user", target.ID, "err", oldErr)
		old = nil
	}
	back := graphicNickTargetURL(target.Nick)
	if action == "remove" {
		if old != nil {
			if _, err := s.st.DeleteGraphicNick(r.Context(), target.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
				s.log.Warn("delete graphic nick", "user", target.ID, "err", err)
				s.redirectWithFlash(w, r, back, "error", "Не удалось удалить графический ник.")
				return
			}
			s.removeMediaFile("nicks", old.Filename)
			if s.hub != nil {
				s.hub.SetGraphicNick(target.ID, "")
			}
		}
		s.redirectWithFlash(w, r, back, "ok", "Графический ник удалён.")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		s.redirectWithFlash(w, r, back, "error", "Выберите файл изображения.")
		return
	}
	defer file.Close()
	img, err := readUploadedImage(file, header, cfg.GraphicNickMaxFileBytes(), cfg.GraphicNickMaxWidth, cfg.GraphicNickMaxHeight)
	if err != nil {
		s.redirectWithFlash(w, r, back, "error", err.Error())
		return
	}
	filename, err := s.saveMediaFile("nicks", "nick", img.Ext, img.Data)
	if err != nil {
		s.log.Error("save graphic nick", "err", err)
		s.redirectWithFlash(w, r, back, "error", "Не удалось сохранить файл.")
		return
	}
	nick := &store.GraphicNick{
		UserID: target.ID, Filename: filename, OriginalName: img.OriginalName,
		MIME: img.MIME, Size: img.Size, Width: img.Width, Height: img.Height,
		UpdatedAt: time.Now().Unix(),
	}
	if err := s.st.SetGraphicNick(r.Context(), nick); err != nil {
		s.removeMediaFile("nicks", filename)
		s.log.Error("set graphic nick", "user", target.ID, "err", err)
		s.redirectWithFlash(w, r, back, "error", "Не удалось сохранить графический ник.")
		return
	}
	if old != nil && old.Filename != filename {
		s.removeMediaFile("nicks", old.Filename)
	}
	if s.hub != nil {
		s.hub.SetGraphicNick(target.ID, chat.GraphicNickURL(target.ID, nick.UpdatedAt))
	}
	s.redirectWithFlash(w, r, back, "ok", "Графический ник установлен.")
}

func (s *Server) handleGraphicNickMedia(w http.ResponseWriter, r *http.Request) {
	id, err := parsePhotoID(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	nick, err := s.st.GetGraphicNick(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	s.serveMediaImage(w, r, "nicks", nick.Filename, nick.MIME)
}
