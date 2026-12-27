package moderation

import (
	"io/fs"
	"strings"
	"testing"

	"chat.php.spb/web"
)

func TestQIPSmileGalleryMatchesBundledFiles(t *testing.T) {
	entries, err := fs.ReadDir(web.FS, "static/smiles/qip")
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".gif") {
			continue
		}
		count++
		file := strings.TrimSuffix(name, ".gif")
		src, ok := SmileFile("qip", file)
		if !ok {
			t.Errorf("QIP gallery does not map %q", file)
			continue
		}
		if want := "/static/smiles/qip/" + name; src != want {
			t.Errorf("QIP gallery %q -> %q, want %q", file, src, want)
		}
	}
	if count == 0 {
		t.Fatal("no bundled QIP GIFs found")
	}
	if got := len(SmileGalleries["qip"].Files); got != count {
		t.Fatalf("QIP gallery has %d mapped files, %d GIFs bundled", got, count)
	}
}
