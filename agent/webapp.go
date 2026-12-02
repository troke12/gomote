package main

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed webapp/*
var webappFS embed.FS

func handleWebApp(w http.ResponseWriter, r *http.Request) {
	sub, err := fs.Sub(webappFS, "webapp")
	if err != nil {
		http.Error(w, "web app unavailable", http.StatusInternalServerError)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/app")
	if path == "" || path == "/" || path == "/index.html" {
		b, err := fs.ReadFile(sub, "index.html")
		if err != nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(b)
		return
	}
	http.StripPrefix("/app/", http.FileServer(http.FS(sub))).ServeHTTP(w, r)
}
