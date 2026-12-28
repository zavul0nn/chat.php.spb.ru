package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

type uploadedImage struct {
	Data         []byte
	Ext          string
	MIME         string
	Width        int
	Height       int
	OriginalName string
	Size         int64
}

func (s *Server) mediaDir(name string) string {
	db := strings.TrimSpace(s.cfg.Database)
	if db == "" || db == ":memory:" {
		return filepath.Join("data", name)
	}
	return filepath.Join(filepath.Dir(db), name)
}

func (s *Server) multipartBodyLimit() int64 {
	limit := int64(64 << 20)
	if s.set == nil {
		return limit
	}
	cfg := s.set.Get()
	if n := cfg.PhotoMaxFileBytes() + (4 << 20); n > limit {
		limit = n
	}
	if n := cfg.GraphicNickMaxFileBytes() + (4 << 20); n > limit {
		limit = n
	}
	return limit
}

func randomMediaFilename(prefix, ext string) (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return prefix + "-" + hex.EncodeToString(b[:]) + ext, nil
}

func uploadSizeLabel(maxBytes int64) string {
	if maxBytes >= 1<<20 && maxBytes%(1<<20) == 0 {
		return fmt.Sprintf("%d МБ", maxBytes>>20)
	}
	if maxBytes >= 1<<10 && maxBytes%(1<<10) == 0 {
		return fmt.Sprintf("%d КБ", maxBytes>>10)
	}
	return fmt.Sprintf("%d байт", maxBytes)
}

func readUploadedImage(file multipart.File, header *multipart.FileHeader, maxBytes int64, maxWidth, maxHeight int) (*uploadedImage, error) {
	if header == nil || file == nil {
		return nil, errors.New("файл не выбран")
	}
	if header.Size > maxBytes {
		return nil, fmt.Errorf("файл больше %s", uploadSizeLabel(maxBytes))
	}
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		return nil, errors.New("не удалось прочитать файл")
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("файл больше %s", uploadSizeLabel(maxBytes))
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("файл не распознан как изображение")
	}
	if config.Width <= 0 || config.Height <= 0 {
		return nil, errors.New("не удалось определить размер изображения")
	}
	if maxWidth > 0 && config.Width > maxWidth {
		return nil, fmt.Errorf("ширина больше %d px", maxWidth)
	}
	if maxHeight > 0 && config.Height > maxHeight {
		return nil, fmt.Errorf("высота больше %d px", maxHeight)
	}
	var ext, mime string
	switch format {
	case "jpeg":
		ext, mime = ".jpg", "image/jpeg"
	case "png":
		ext, mime = ".png", "image/png"
	case "gif":
		ext, mime = ".gif", "image/gif"
	default:
		return nil, errors.New("поддерживаются только JPEG, PNG и GIF")
	}
	name := ""
	if header.Filename != "" {
		name = filepath.Base(header.Filename)
		if len([]rune(name)) > 200 {
			name = string([]rune(name)[:200])
		}
	}
	return &uploadedImage{
		Data: data, Ext: ext, MIME: mime,
		Width: config.Width, Height: config.Height,
		OriginalName: name, Size: int64(len(data)),
	}, nil
}

func (s *Server) saveMediaFile(dirName, prefix, ext string, data []byte) (string, error) {
	dir := s.mediaDir(dirName)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}
	filename, err := randomMediaFilename(prefix, ext)
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, filename)
	dst, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return "", err
	}
	_, writeErr := dst.Write(data)
	closeErr := dst.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(path)
		if writeErr != nil {
			return "", writeErr
		}
		return "", closeErr
	}
	return filename, nil
}

func (s *Server) removeMediaFile(dirName, filename string) {
	if filename == "" {
		return
	}
	_ = os.Remove(filepath.Join(s.mediaDir(dirName), filepath.Base(filename)))
}

func (s *Server) loadUserMediaFiles(ctx context.Context, userID int64) ([]string, string) {
	var photoFiles []string
	photos, err := s.st.ListProfilePhotosByUser(ctx, userID)
	if err != nil {
		s.log.Warn("load user media photos", "user", userID, "err", err)
	} else {
		photoFiles = make([]string, 0, len(photos))
		for _, photo := range photos {
			photoFiles = append(photoFiles, photo.Filename)
		}
	}
	nickFile := ""
	if nick, err := s.st.GetGraphicNick(ctx, userID); err == nil {
		nickFile = nick.Filename
	}
	return photoFiles, nickFile
}

func (s *Server) serveMediaImage(w http.ResponseWriter, r *http.Request, dirName, filename, mime string) {
	file, err := os.Open(filepath.Join(s.mediaDir(dirName), filepath.Base(filename)))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if mime != "" {
		w.Header().Set("Content-Type", mime)
	}
	w.Header().Set("Cache-Control", "private, max-age=600")
	http.ServeContent(w, r, filename, info.ModTime(), file)
}
