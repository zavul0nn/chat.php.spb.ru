package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"chat.php.spb/internal/moderation"
	"chat.php.spb/internal/store"
)

const (
	maxBanMaskNickRunes = 500
	maxBanMaskHostRunes = 1000
	maxBanMinutes       = 10 * 365 * 24 * 60 // ten years
	maxBanLevel         = 1000
	maxBanReasonRunes   = 500
)

type adminBanRow struct {
	store.Ban
	Expired   bool
	CanDelete bool
}

func banMaskString(ban *store.Ban) string {
	return fmt.Sprintf("%s|%s|%s", ban.Nick, ban.Access, ban.Host)
}

func (s *Server) handleAdminBansGet(w http.ResponseWriter, r *http.Request) {
	actor, access, ok := s.requireRight(w, r, "banlist")
	if !ok {
		return
	}
	cfg := s.set.Get()
	bans, err := s.st.ListBans(r.Context())
	if err != nil {
		s.log.Warn("list bans", "err", err)
		s.renderMessage(w, r, http.StatusInternalServerError, "Ошибка", "Не удалось загрузить список банов.")
		return
	}
	now := time.Now().Unix()
	canDelete := access >= cfg.AccessLevel("delban")
	rows := make([]adminBanRow, 0, len(bans))
	for i := range bans {
		b := bans[i]
		rows = append(rows, adminBanRow{
			Ban:       b,
			Expired:   b.ExpiresAt != 0 && b.ExpiresAt <= now,
			CanDelete: canDelete && b.BanLevel <= access,
		})
	}
	query := r.URL.Query()
	defaultLevel := access
	maxLevel := access
	if s.isOwner(actor) {
		maxLevel = maxBanLevel
	}
	s.render(w, r, http.StatusOK, "admin_bans", map[string]any{
		"Title":           "Баны",
		"AdminTab":        "bans",
		"Bans":            rows,
		"CanAdd":          access >= cfg.AccessLevel("addban"),
		"DefaultBanLevel": defaultLevel,
		"MaxBanLevel":     maxLevel,
		"MinutesMax":      maxBanMinutes,
		"FormNick":        strings.TrimSpace(query.Get("nick")),
		"FormAccess":      strings.TrimSpace(query.Get("access")),
		"FormHost":        strings.TrimSpace(query.Get("host")),
		"FormReason":      strings.TrimSpace(query.Get("reason")),
	})
}

func normalizeBanMask(raw string, maxRunes int) (string, error) {
	mask := strings.TrimSpace(raw)
	if mask == "" {
		return "*", nil
	}
	if utf8.RuneCountInString(mask) > maxRunes {
		return "", fmt.Errorf("маска слишком длинная")
	}
	for _, r := range mask {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return "", fmt.Errorf("маска содержит недопустимые символы")
		}
	}
	return mask, nil
}

func (s *Server) banMatchesOwner(ctx context.Context, ban *store.Ban) bool {
	if s.ownerNick == "" {
		return false
	}
	candidate := moderation.BanCandidate{
		Nick: s.ownerNick, Access: 1000, Authenticated: true,
	}
	if owner, err := s.st.GetUserByNick(ctx, s.ownerNick); err == nil {
		candidate.Nick = owner.Nick
		candidate.IP = owner.LastIP
		candidate.Host = owner.LastHost
	}
	return moderation.MatchesBan(ban, candidate)
}

func (s *Server) handleAdminBanAddPost(w http.ResponseWriter, r *http.Request) {
	actor, access, ok := s.requireRight(w, r, "addban")
	if !ok {
		return
	}
	_ = r.ParseForm()

	nickMask, err := normalizeBanMask(r.PostFormValue("nick"), maxBanMaskNickRunes)
	if err != nil {
		s.redirectWithFlash(w, r, "/admin/bans", "error", "Ник: "+err.Error()+".")
		return
	}
	accessMask, err := normalizeBanMask(r.PostFormValue("access"), maxBanMaskNickRunes)
	if err != nil {
		s.redirectWithFlash(w, r, "/admin/bans", "error", "Доступ: "+err.Error()+".")
		return
	}
	hostMask, err := normalizeBanMask(r.PostFormValue("host"), maxBanMaskHostRunes)
	if err != nil {
		s.redirectWithFlash(w, r, "/admin/bans", "error", "Хост: "+err.Error()+".")
		return
	}
	reason := strings.TrimSpace(r.PostFormValue("reason"))
	if utf8.RuneCountInString(reason) > maxBanReasonRunes {
		s.redirectWithFlash(w, r, "/admin/bans", "error", "Причина длиннее 500 символов.")
		return
	}

	minutes := 0
	if raw := strings.TrimSpace(r.PostFormValue("minutes")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			s.redirectWithFlash(w, r, "/admin/bans", "error", "Некорректный срок бана.")
			return
		}
		if n > maxBanMinutes {
			s.redirectWithFlash(w, r, "/admin/bans", "error", "Срок бана слишком большой.")
			return
		}
		minutes = n
	}

	banLevel := access
	if raw := strings.TrimSpace(r.PostFormValue("banlevel")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > maxBanLevel {
			s.redirectWithFlash(w, r, "/admin/bans", "error", "Укажите banlevel от 0 до 1000.")
			return
		}
		banLevel = n
	}
	if !s.isOwner(actor) && banLevel > access {
		banLevel = access
	}

	now := time.Now()
	ban := &store.Ban{
		Nick:      nickMask,
		Access:    accessMask,
		Host:      hostMask,
		BanLevel:  banLevel,
		Reason:    reason,
		CreatedBy: actor.Nick,
		CreatedAt: now.Unix(),
	}
	if minutes > 0 {
		ban.ExpiresAt = now.Add(time.Duration(minutes) * time.Minute).Unix()
	}

	if s.banMatchesOwner(r.Context(), ban) {
		s.redirectWithFlash(w, r, "/admin/bans", "error", "Нельзя забанить владельца чата.")
		return
	}
	for _, online := range s.hub.OnlineSnapshot() {
		if !online.Auth || online.Access <= 0 || online.Access < access {
			continue
		}
		candidate := moderation.BanCandidate{
			Nick: online.Nick, IP: online.IP, Host: online.Host,
			Access: online.Access, Authenticated: online.Auth,
		}
		if moderation.MatchesBan(ban, candidate) {
			s.redirectWithFlash(w, r, "/admin/bans", "error",
				"Нельзя забанить администратора "+online.Nick+" с уровнем не ниже вашего.")
			return
		}
	}
	existing, err := s.st.GetBanByMask(r.Context(), ban.Nick, ban.Access, ban.Host)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.log.Warn("find ban by mask", "err", err)
		s.redirectWithFlash(w, r, "/admin/bans", "error", "Не удалось проверить существующий бан.")
		return
	}
	if existing != nil && existing.BanLevel > ban.BanLevel {
		s.redirectWithFlash(w, r, "/admin/bans", "error",
			"Бан с этой маской уже действует с более высоким уровнем.")
		return
	}
	if _, err := s.st.UpsertBan(r.Context(), ban); err != nil {
		s.log.Error("upsert ban", "err", err)
		s.redirectWithFlash(w, r, "/admin/bans", "error", "Не удалось сохранить бан.")
		return
	}
	if s.stats != nil {
		s.stats.RecordBan(now)
	}
	kick := r.PostFormValue("kick") != ""
	if kick {
		message := "Вы забанены администратором."
		if reason != "" {
			message += " Причина: " + reason
		}
		s.hub.KickByBan(*ban, message, "/")
	}
	term := "навсегда"
	if minutes > 0 {
		term = fmt.Sprintf("%d мин.", minutes)
	}
	details := fmt.Sprintf("banlevel=%d, срок: %s, причина: %s, кик: %t",
		ban.BanLevel, term, reason, kick)
	s.adminLogAction(r.Context(), actor, "addban", banMaskString(ban), details, s.clientIP(r))
	s.notifyStaff("viewaddban",
		fmt.Sprintf("ADDBAN: %s -> %s; %s", actor.Nick, banMaskString(ban), details))
	s.redirectWithFlash(w, r, "/admin/bans", "ok", "Бан добавлен.")
}

func (s *Server) handleAdminBanDeletePost(w http.ResponseWriter, r *http.Request) {
	actor, access, ok := s.requireRight(w, r, "delban")
	if !ok {
		return
	}
	id, ok := parsePathID(r, "id")
	if !ok {
		s.redirectWithFlash(w, r, "/admin/bans", "error", "Бан не найден.")
		return
	}
	ban, err := s.st.GetBan(r.Context(), id)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			s.log.Warn("get ban", "id", id, "err", err)
		}
		s.redirectWithFlash(w, r, "/admin/bans", "error", "Бан не найден.")
		return
	}
	if ban.BanLevel > access {
		s.redirectWithFlash(w, r, "/admin/bans", "error",
			"Нельзя снять бан с уровнем выше вашего.")
		return
	}
	if err := s.st.DeleteBan(r.Context(), ban.ID); err != nil {
		s.log.Error("delete ban", "id", ban.ID, "err", err)
		s.redirectWithFlash(w, r, "/admin/bans", "error", "Не удалось снять бан.")
		return
	}
	s.adminLogAction(r.Context(), actor, "delban", banMaskString(ban), "бан снят", s.clientIP(r))
	s.notifyStaff("viewaddban",
		fmt.Sprintf("DELBAN: %s -> %s", actor.Nick, banMaskString(ban)))
	s.redirectWithFlash(w, r, "/admin/bans", "ok", "Бан снят.")
}
