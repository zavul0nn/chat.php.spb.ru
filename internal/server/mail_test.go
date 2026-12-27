package server

import (
	"strings"
	"testing"
)

func TestBuildMailMessage(t *testing.T) {
	msg := string(buildMailMessage(
		"chat@example.com", "user@example.com",
		"Восстановление пароля", "Здравствуйте!\nСсылка внутри."))
	for _, want := range []string{
		"From: chat@example.com\r\n",
		"To: user@example.com\r\n",
		"Subject: =?utf-8?q?",
		"MIME-Version: 1.0\r\n",
		"Content-Type: text/plain; charset=UTF-8\r\n",
		"\r\nЗдравствуйте!\r\nСсылка внутри.\r\n",
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("message does not contain %q:\n%s", want, msg)
		}
	}
	if strings.Contains(strings.SplitN(msg, "\r\n\r\n", 2)[0], "\n\n") {
		t.Fatal("mail headers use bare LF line endings")
	}
}
