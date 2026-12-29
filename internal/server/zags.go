package server

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"chat.php.spb/internal/store"
)

func parseZagsID(raw string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("bad id")
	}
	return id, nil
}

func marriagePartnerNick(m *store.Marriage, userID int64) string {
	if m == nil {
		return ""
	}
	if m.ProposerID == userID {
		return m.PartnerNick
	}
	return m.ProposerNick
}

func marriageStatusLabel(status string) string {
	switch status {
	case "pending":
		return "заявка"
	case "active":
		return "в браке"
	case "declined":
		return "отклонена"
	case "cancelled":
		return "отменена"
	case "divorced":
		return "развод"
	default:
		return status
	}
}

func (s *Server) handleZags(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	data := map[string]any{
		"Title": "ЗАГС",
	}
	marriages, err := s.st.ListActiveMarriages(r.Context(), 100)
	if err != nil {
		s.log.Warn("list active marriages", "err", err)
	}
	data["Marriages"] = marriages
	divorces, err := s.st.ListRecentDivorces(r.Context(), 10)
	if err != nil {
		s.log.Warn("list recent divorces", "err", err)
	}
	data["RecentDivorces"] = divorces
	if user != nil {
		current, err := s.st.ActiveMarriageForUser(r.Context(), user.ID)
		if err == nil {
			data["Current"] = current
			data["CurrentPartner"] = marriagePartnerNick(current, user.ID)
		} else if !errors.Is(err, store.ErrNotFound) {
			s.log.Warn("load own marriage", "err", err)
		}
		if current == nil {
			incoming, err := s.st.ListPendingProposalsForPartner(r.Context(), user.ID)
			if err != nil {
				s.log.Warn("list incoming proposals", "err", err)
			}
			outgoing, err := s.st.ListPendingProposalsFromProposer(r.Context(), user.ID)
			if err != nil {
				s.log.Warn("list outgoing proposals", "err", err)
			}
			data["Incoming"] = incoming
			data["Outgoing"] = outgoing
		}
	}
	s.render(w, r, http.StatusOK, "zags", data)
}

func (s *Server) handleZagsPropose(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		s.redirectWithFlash(w, r, "/", "error", "Войдите, чтобы сделать предложение.")
		return
	}
	if err := r.ParseForm(); err != nil {
		s.redirectWithFlash(w, r, "/zags", "error", "Некорректная форма.")
		return
	}
	partnerNick := strings.TrimSpace(r.PostFormValue("partner"))
	message := strings.TrimSpace(r.PostFormValue("message"))
	if partnerNick == "" || runeLen(partnerNick) > 64 {
		s.redirectWithFlash(w, r, "/zags", "error", "Укажите ник пользователя.")
		return
	}
	if runeLen(message) > 1000 {
		s.redirectWithFlash(w, r, "/zags", "error", "Сообщение слишком длинное (максимум 1000 символов).")
		return
	}
	partner, err := s.st.GetUserByNick(r.Context(), partnerNick)
	if errors.Is(err, store.ErrNotFound) {
		s.redirectWithFlash(w, r, "/zags", "error", "Пользователь не найден.")
		return
	}
	if err != nil {
		s.log.Warn("zags partner lookup", "nick", partnerNick, "err", err)
		s.redirectWithFlash(w, r, "/zags", "error", "Не удалось найти пользователя.")
		return
	}
	if partner.ID == user.ID {
		s.redirectWithFlash(w, r, "/zags", "error", "Нельзя сделать предложение самому себе.")
		return
	}
	proposal := &store.Marriage{
		ProposerID: user.ID, PartnerID: partner.ID,
		ProposerNick: user.Nick, PartnerNick: partner.Nick, Message: message,
	}
	if err := s.st.CreateMarriageProposal(r.Context(), proposal); err != nil {
		switch {
		case errors.Is(err, store.ErrMarriageConflict):
			s.redirectWithFlash(w, r, "/zags", "error", "У одного из вас уже есть активный брак.")
		case errors.Is(err, store.ErrPendingProposal):
			s.redirectWithFlash(w, r, "/zags", "error", "У вас уже есть отправленная заявка. Дождитесь ответа или отмените её.")
		default:
			s.log.Warn("create marriage proposal", "err", err)
			s.redirectWithFlash(w, r, "/zags", "error", "Не удалось отправить предложение.")
		}
		return
	}
	s.redirectWithFlash(w, r, "/zags", "ok", "Предложение отправлено.")
}

func (s *Server) handleZagsAccept(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		s.redirectWithFlash(w, r, "/", "error", "Войдите.")
		return
	}
	if err := r.ParseForm(); err != nil {
		s.redirectWithFlash(w, r, "/zags", "error", "Некорректная форма.")
		return
	}
	id, err := parseZagsID(r.PostFormValue("marriage_id"))
	if err != nil {
		s.redirectWithFlash(w, r, "/zags", "error", "Заявка не найдена.")
		return
	}
	if err := s.st.AcceptMarriageProposal(r.Context(), id, user.ID); err != nil {
		if errors.Is(err, store.ErrMarriageConflict) {
			s.redirectWithFlash(w, r, "/zags", "error", "У одного из вас уже есть активный брак.")
		} else if errors.Is(err, store.ErrNotFound) {
			s.redirectWithFlash(w, r, "/zags", "error", "Заявка не найдена.")
		} else {
			s.log.Warn("accept marriage proposal", "err", err)
			s.redirectWithFlash(w, r, "/zags", "error", "Не удалось принять предложение.")
		}
		return
	}
	s.redirectWithFlash(w, r, "/zags", "ok", "Брак зарегистрирован.")
}

func (s *Server) handleZagsDecline(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		s.redirectWithFlash(w, r, "/", "error", "Войдите.")
		return
	}
	if err := r.ParseForm(); err != nil {
		s.redirectWithFlash(w, r, "/zags", "error", "Некорректная форма.")
		return
	}
	id, err := parseZagsID(r.PostFormValue("marriage_id"))
	if err != nil {
		s.redirectWithFlash(w, r, "/zags", "error", "Заявка не найдена.")
		return
	}
	if err := s.st.DeclineMarriageProposal(r.Context(), id, user.ID); err != nil {
		s.redirectWithFlash(w, r, "/zags", "error", "Заявка не найдена.")
		return
	}
	s.redirectWithFlash(w, r, "/zags", "ok", "Предложение отклонено.")
}

func (s *Server) handleZagsCancel(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		s.redirectWithFlash(w, r, "/", "error", "Войдите.")
		return
	}
	if err := r.ParseForm(); err != nil {
		s.redirectWithFlash(w, r, "/zags", "error", "Некорректная форма.")
		return
	}
	id, err := parseZagsID(r.PostFormValue("marriage_id"))
	if err != nil {
		s.redirectWithFlash(w, r, "/zags", "error", "Заявка не найдена.")
		return
	}
	if err := s.st.CancelMarriageProposal(r.Context(), id, user.ID); err != nil {
		s.redirectWithFlash(w, r, "/zags", "error", "Заявка не найдена.")
		return
	}
	s.redirectWithFlash(w, r, "/zags", "ok", "Заявка отменена.")
}

func (s *Server) handleZagsDivorce(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		s.redirectWithFlash(w, r, "/", "error", "Войдите.")
		return
	}
	if err := r.ParseForm(); err != nil {
		s.redirectWithFlash(w, r, "/zags", "error", "Некорректная форма.")
		return
	}
	id, err := parseZagsID(r.PostFormValue("marriage_id"))
	if err != nil {
		s.redirectWithFlash(w, r, "/zags", "error", "Брак не найден.")
		return
	}
	reason := strings.TrimSpace(r.PostFormValue("reason"))
	if reason == "" {
		s.redirectWithFlash(w, r, "/zags", "error", "Укажите причину развода.")
		return
	}
	if runeLen(reason) > 500 {
		s.redirectWithFlash(w, r, "/zags", "error", "Причина слишком длинная (максимум 500 символов).")
		return
	}
	if err := s.st.DivorceMarriage(r.Context(), id, user.ID, reason); err != nil {
		s.redirectWithFlash(w, r, "/zags", "error", "Брак не найден.")
		return
	}
	s.redirectWithFlash(w, r, "/zags", "ok", "Брак расторгнут.")
}

func (s *Server) handleMarriageCertificate(w http.ResponseWriter, r *http.Request) {
	id, err := parseZagsID(r.URL.Query().Get("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	m, err := s.st.GetMarriage(r.Context(), id)
	if err != nil || m.Status != "active" {
		http.NotFound(w, r)
		return
	}
	s.render(w, r, http.StatusOK, "marriage_certificate", map[string]any{
		"Title":    "Свидетельство о браке",
		"Marriage": m,
	})
}

func (s *Server) handleAdminZagsGet(w http.ResponseWriter, r *http.Request) {
	_, _, ok := s.requireRightOrOwner(w, r, "admin_chat")
	if !ok {
		return
	}
	marriages, err := s.st.ListMarriages(r.Context(), 300)
	if err != nil {
		s.log.Warn("admin list marriages", "err", err)
	}
	s.render(w, r, http.StatusOK, "admin_zags", map[string]any{
		"Title":     "ЗАГС",
		"AdminTab":  "zags",
		"Marriages": marriages,
		"Status":    marriageStatusLabel,
		"Now":       time.Now().Unix(),
	})
}

func (s *Server) handleAdminZagsDelete(w http.ResponseWriter, r *http.Request) {
	actor, _, ok := s.requireRightOrOwner(w, r, "admin_chat")
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		s.redirectWithFlash(w, r, "/admin/zags", "error", "Некорректная форма.")
		return
	}
	id, err := parseZagsID(r.PostFormValue("marriage_id"))
	if err != nil {
		s.redirectWithFlash(w, r, "/admin/zags", "error", "Запись не найдена.")
		return
	}
	if err := s.st.DeleteMarriage(r.Context(), id); err != nil {
		s.redirectWithFlash(w, r, "/admin/zags", "error", "Запись не найдена.")
		return
	}
	s.adminLogAction(r.Context(), actor, "zagsdelete", strconv.FormatInt(id, 10), "удалена запись ЗАГС", s.clientIP(r))
	s.redirectWithFlash(w, r, "/admin/zags", "ok", "Запись ЗАГС удалена.")
}
