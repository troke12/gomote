package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var safeUploadName = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

func handleSessionUpload(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sess := manager.Find(id)
	if sess == nil {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20+4096)
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		http.Error(w, "file too large (10 MB max)", http.StatusRequestEntityTooLarge)
		return
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "file is required", http.StatusBadRequest)
		return
	}
	defer f.Close()
	if hdr.Size > 10<<20 {
		http.Error(w, "file too large (10 MB max)", http.StatusRequestEntityTooLarge)
		return
	}
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	ext, ok := sniffImageExt(head)
	if !ok {
		http.Error(w, "unsupported image type; PNG/JPEG/WebP only", http.StatusBadRequest)
		return
	}
	dir := filepath.Join(os.TempDir(), "gomote-uploads", sanitizeID(id))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	base := strings.TrimSuffix(safeUploadName.ReplaceAllString(filepath.Base(hdr.Filename), "_"), ext)
	if base == "" || base == "." || base == "_" {
		base = "image"
	}
	name := fmt.Sprintf("%d-%s%s", time.Now().Unix(), base, ext)
	target := filepath.Join(dir, name)
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer out.Close()
	if _, err := out.Write(head); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if _, err := io.Copy(out, io.LimitReader(f, 10<<20-int64(len(head))+1)); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"path": target, "session_id": id, "cwd": sess.Cwd})
}

func sniffImageExt(head []byte) (string, bool) {
	switch {
	case len(head) >= 8 && string(head[:8]) == "\x89PNG\r\n\x1a\n":
		return ".png", true
	case len(head) >= 3 && head[0] == 0xff && head[1] == 0xd8 && head[2] == 0xff:
		return ".jpg", true
	case len(head) >= 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WEBP":
		return ".webp", true
	default:
		return "", false
	}
}

func sanitizeID(id string) string {
	clean := safeUploadName.ReplaceAllString(id, "_")
	if clean == "" {
		return "session"
	}
	return clean
}
