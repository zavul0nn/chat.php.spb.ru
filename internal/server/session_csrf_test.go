package server

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"chat.php.spb/internal/store"
)

func multipartCSRFRequest(t *testing.T, includeToken bool) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	if includeToken {
		if err := writer.WriteField("csrf", "csrf-token"); err != nil {
			t.Fatal(err)
		}
	}
	part, err := writer.CreateFormFile("file", "test.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("not really an image")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/upload", &buf)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req = req.WithContext(context.WithValue(req.Context(), sessionContextKey,
		&reqSession{Sess: &store.Session{CSRF: "csrf-token"}}))
	return req
}

func TestCSRFAcceptsMultipartForm(t *testing.T) {
	called := false
	handler := (&Server{}).withCSRF(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, multipartCSRFRequest(t, true))
	if rec.Code != http.StatusNoContent || !called {
		t.Fatalf("multipart CSRF flow: status=%d called=%v body=%q", rec.Code, called, rec.Body.String())
	}
}

func TestCSRFRejectsMultipartWithoutToken(t *testing.T) {
	handler := (&Server{}).withCSRF(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("next handler was called without a token")
	}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, multipartCSRFRequest(t, false))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("missing multipart CSRF token status = %d", rec.Code)
	}
}
