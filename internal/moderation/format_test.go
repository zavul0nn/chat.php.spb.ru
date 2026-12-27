package moderation

import (
	"strings"
	"testing"
)

func testConfig() FormatConfig {
	return FormatConfig{
		MaxText: 1000, MaxHTML: 1300, MaxSmiles: 4, MaxURLs: 3,
		ParseURLs: true, ParseSmiles: true,
	}
}

func TestFormatEscapesHTML(t *testing.T) {
	f, err := FormatMessage(`<script>alert("x")</script>`, testConfig())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(f.HTML, "<script>") {
		t.Fatalf("raw script leaked: %s", f.HTML)
	}
	if !strings.Contains(f.HTML, "&lt;script&gt;") {
		t.Fatalf("expected escaped script: %s", f.HTML)
	}
}

func TestFormatSmileShortcutAndLimit(t *testing.T) {
	cfg := testConfig()
	cfg.MaxSmiles = 2
	f, err := FormatMessage("привет :) ;) :)", cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.HTML, "/smiles/1/1.gif") {
		t.Fatalf("smile image missing: %s", f.HTML)
	}
	if strings.Count(f.HTML, "<img ") != 2 {
		t.Fatalf("expected two images, got: %s", f.HTML)
	}
	if f.Smiles != 3 {
		t.Fatalf("smiles count = %d", f.Smiles)
	}
}

func TestFormatQIPSmile(t *testing.T) {
	f, err := FormatMessage(":qip/bj:", testConfig())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.HTML, "/smiles/qip/bj.gif") {
		t.Fatalf("QIP smile image missing: %s", f.HTML)
	}
	if f.Smiles != 1 {
		t.Fatalf("smiles count = %d", f.Smiles)
	}
}

func TestFormatURL(t *testing.T) {
	f, err := FormatMessage("сайт https://example.com/path?a=1&b=2", testConfig())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.HTML, `href="https://example.com/path?a=1&amp;b=2"`) {
		t.Fatalf("url not linked/escaped: %s", f.HTML)
	}
	if f.URLs != 1 {
		t.Fatalf("urls count = %d", f.URLs)
	}
	f2, _ := FormatMessage("example.com", testConfig())
	if !strings.Contains(f2.HTML, `href="http://example.com"`) {
		t.Fatalf("bare domain not linked: %s", f2.HTML)
	}
}

func TestFormatTranslitSkipsNicks(t *testing.T) {
	cfg := testConfig()
	cfg.Transliterate = true
	cfg.KnownNick = func(s string) bool { return s == "Privet" }
	f, err := FormatMessage("Privet hello", cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.Plain, "Privet хелло") {
		t.Fatalf("unexpected plain: %q", f.Plain)
	}
	f3, _ := FormatMessage("Privet", FakeConfigNoSkip())
	if !strings.Contains(f3.Plain, "Привет") {
		t.Fatalf("transliteration failed: %q", f3.Plain)
	}
}

func FakeConfigNoSkip() FormatConfig {
	c := testConfig()
	c.Transliterate = true
	return c
}

func TestMat(t *testing.T) {
	n, _ := MatCount("ну и хуй")
	if n == 0 {
		t.Fatal("expected mat match")
	}
	n, _ = MatCount("л о х")
	if n == 0 {
		t.Fatal("expected spaced mat match")
	}
}
