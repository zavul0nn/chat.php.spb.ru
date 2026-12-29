package server

import (
	"net/http"
	"strconv"
	"strings"

	"chat.php.spb/internal/domain"
	"chat.php.spb/internal/moderation"
)

const personalSmileLimit = 200

type personalSmileView struct {
	Code    string
	Src     string
	Index   int
	IsFirst bool
	IsLast  bool
}

func parseSmileCode(raw string) (code, src string, ok bool) {
	raw = strings.TrimSpace(raw)
	raw = strings.Trim(raw, ":")
	parts := strings.SplitN(raw, "/", 2)
	if len(parts) != 2 {
		return "", "", false
	}
	gallery := strings.TrimSpace(parts[0])
	file := strings.TrimSpace(parts[1])
	if gallery == "" || file == "" {
		return "", "", false
	}
	src, ok = moderation.SmileFile(gallery, file)
	if !ok {
		return "", "", false
	}
	return ":" + gallery + "/" + file + ":", src, true
}

func personalSmileViews(codes []string) []personalSmileView {
	out := make([]personalSmileView, 0, len(codes))
	for i, code := range codes {
		_, src, ok := parseSmileCode(code)
		if !ok {
			continue
		}
		out = append(out, personalSmileView{
			Code: code, Src: src, Index: i,
			IsFirst: i == 0, IsLast: i == len(codes)-1,
		})
	}
	return out
}

func (s *Server) handleMySmilesGet(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		s.redirectWithFlash(w, r, "/", "error", "Войдите, чтобы настроить личные смайлы.")
		return
	}
	cfg := s.set.Get()
	us := domain.LoadUserSettings(user.SettingsJSON, cfg)
	domain.SanitizeUserSettings(&us, s.userAccess(user), cfg)
	s.render(w, r, http.StatusOK, "my_smiles", map[string]any{
		"Title":  "Личные смайлы",
		"Smiles": personalSmileViews(us.PersonalSmiles),
		"Count":  len(us.PersonalSmiles),
		"Limit":  personalSmileLimit,
	})
}

func (s *Server) handleMySmilesPost(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		s.redirectWithFlash(w, r, "/", "error", "Войдите, чтобы настроить личные смайлы.")
		return
	}
	if err := r.ParseForm(); err != nil {
		s.redirectWithFlash(w, r, "/my-smiles", "error", "Некорректная форма.")
		return
	}
	cfg := s.set.Get()
	us := domain.LoadUserSettings(user.SettingsJSON, cfg)
	domain.SanitizeUserSettings(&us, s.userAccess(user), cfg)
	action := strings.TrimSpace(r.PostFormValue("action"))
	flashKind, flashText := "ok", "Личные смайлы сохранены."

	switch action {
	case "add":
		code, _, ok := parseSmileCode(r.PostFormValue("code"))
		if !ok {
			flashKind, flashText = "error", "Недопустимый код смайлика. Пример: :1/10:"
			break
		}
		if len(us.PersonalSmiles) >= personalSmileLimit {
			flashKind, flashText = "error", "Достигнут лимит: 200 смайлов."
			break
		}
		for _, existing := range us.PersonalSmiles {
			if existing == code {
				flashKind, flashText = "error", "Такой смайлик уже есть в личной галерее."
				code = ""
				break
			}
		}
		if code != "" {
			us.PersonalSmiles = append(us.PersonalSmiles, code)
			flashText = "Смайлик добавлен."
		}
	case "delete", "move-left", "move-right":
		index, err := strconv.Atoi(strings.TrimSpace(r.PostFormValue("index")))
		if err != nil || index < 0 || index >= len(us.PersonalSmiles) {
			flashKind, flashText = "error", "Смайлик не найден."
			break
		}
		switch action {
		case "delete":
			us.PersonalSmiles = append(us.PersonalSmiles[:index], us.PersonalSmiles[index+1:]...)
			flashText = "Смайлик удалён."
		case "move-left":
			if index == 0 {
				flashKind, flashText = "error", "Смайлик уже первый."
				break
			}
			us.PersonalSmiles[index-1], us.PersonalSmiles[index] =
				us.PersonalSmiles[index], us.PersonalSmiles[index-1]
			flashText = "Порядок изменён."
		case "move-right":
			if index >= len(us.PersonalSmiles)-1 {
				flashKind, flashText = "error", "Смайлик уже последний."
				break
			}
			us.PersonalSmiles[index+1], us.PersonalSmiles[index] =
				us.PersonalSmiles[index], us.PersonalSmiles[index+1]
			flashText = "Порядок изменён."
		}
	default:
		flashKind, flashText = "error", "Неизвестное действие."
	}

	if flashKind == "error" {
		s.redirectWithFlash(w, r, "/my-smiles", flashKind, flashText)
		return
	}
	if err := s.st.UpdateUserSettingsJSON(r.Context(), user.ID, us.JSON()); err != nil {
		s.log.Error("save personal smiles", "user", user.ID, "err", err)
		s.redirectWithFlash(w, r, "/my-smiles", "error", "Не удалось сохранить личные смайлы.")
		return
	}
	s.hub.RefreshUser(r.Context(), user.ID)
	s.redirectWithFlash(w, r, "/my-smiles", flashKind, flashText)
}
