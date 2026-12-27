package server

import (
	"errors"
	"mime"
	"net"
	"net/smtp"
	"strings"

	"chat.php.spb/internal/domain"
)

func (s *Server) smtpConfigured() bool {
	return strings.TrimSpace(s.cfg.SMTPAddr) != "" && strings.TrimSpace(s.cfg.SMTPFrom) != ""
}

// sendMail sends a plain-text UTF-8 e-mail using the SMTP settings from the
// bootstrap config. STARTTLS is negotiated by net/smtp when the server offers
// it (typically port 587).
func (s *Server) sendMail(to, subject, body string) error {
	if !s.smtpConfigured() {
		return errors.New("smtp is not configured")
	}
	to = strings.TrimSpace(to)
	from := strings.TrimSpace(s.cfg.SMTPFrom)
	if !domain.ValidEmail(to) || strings.ContainsAny(to, "\r\n") {
		return errors.New("invalid recipient")
	}
	if !domain.ValidEmail(from) || strings.ContainsAny(from, "\r\n") {
		return errors.New("invalid sender")
	}
	var auth smtp.Auth
	if strings.TrimSpace(s.cfg.SMTPUser) != "" {
		host, _, err := net.SplitHostPort(s.cfg.SMTPAddr)
		if err != nil {
			host = s.cfg.SMTPAddr
		}
		auth = smtp.PlainAuth("", s.cfg.SMTPUser, s.cfg.SMTPPassword, host)
	}
	msg := buildMailMessage(from, to, subject, body)
	return smtp.SendMail(s.cfg.SMTPAddr, auth, from, []string{to}, msg)
}

func buildMailMessage(from, to, subject, body string) []byte {
	var b strings.Builder
	b.WriteString("From: " + from + "\r\n")
	b.WriteString("To: " + to + "\r\n")
	b.WriteString("Subject: " + mime.QEncoding.Encode("utf-8", subject) + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	b.WriteString("Content-Transfer-Encoding: 8bit\r\n\r\n")
	body = strings.ReplaceAll(body, "\r\n", "\n")
	body = strings.ReplaceAll(body, "\n", "\r\n")
	b.WriteString(body)
	if !strings.HasSuffix(body, "\r\n") {
		b.WriteString("\r\n")
	}
	return []byte(b.String())
}
