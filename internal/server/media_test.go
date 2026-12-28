package server

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"testing"
)

func testPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for x := 0; x < width; x++ {
		for y := 0; y < height; y++ {
			img.Set(x, y, color.RGBA{R: 200, G: 100, B: 50, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func uploadedTestImage(t *testing.T, data []byte) (multipart.File, *multipart.FileHeader) {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("file", "test.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	reader := multipart.NewReader(&buf, writer.Boundary())
	form, err := reader.ReadForm(1 << 20)
	if err != nil {
		t.Fatal(err)
	}
	header := form.File["file"][0]
	file, err := header.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = file.Close()
		_ = form.RemoveAll()
	})
	return file, header
}

func TestReadUploadedImage(t *testing.T) {
	file, header := uploadedTestImage(t, testPNG(t, 2, 2))
	got, err := readUploadedImage(file, header, 1<<20, 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	if got.Width != 2 || got.Height != 2 || got.MIME != "image/png" || got.Ext != ".png" {
		t.Fatalf("uploaded image = %#v", got)
	}

	bigFile, bigHeader := uploadedTestImage(t, testPNG(t, 20, 20))
	if _, err := readUploadedImage(bigFile, bigHeader, 1<<20, 10, 10); err == nil {
		t.Fatal("oversized dimensions were accepted")
	}
}
