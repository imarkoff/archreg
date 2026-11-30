// Command serve builds the WASM app and serves web/ for local development.
//
//	go run ./cmd/serve            # http://localhost:8080
//	go run ./cmd/serve -addr :3000 -build=false
//
// With Lantmäteriet credentials (LM_CLIENT_ID / LM_CLIENT_SECRET, from the
// environment or .env) it also serves detaljplaner for all of Sweden, fetched
// from the API on demand and cached under -cache. Without them it serves the
// static files in web/data/plans, so web/ also works on any static host.
package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/martin/archreg/engine/ngp"
)

func main() {
	addr := flag.String("addr", "localhost:8080", "listen address")
	dir := flag.String("dir", "web", "directory to serve")
	build := flag.Bool("build", true, "build web/wasm/app.wasm first")
	cache := flag.String("cache", "cache/plans", "where plans fetched on demand are cached")
	maxAge := flag.Duration("max-age", 7*24*time.Hour, "refetch cached plans older than this")
	useLive := flag.Bool("live", true, "fetch plans from Lantmäteriet on demand when credentials are set")
	flag.Parse()
	ngp.LoadDotEnv(".env")

	var lv *live
	if lmID := ngp.Secret("LM_CLIENT_ID"); *useLive && lmID != "" {
		c, err := ngp.New(lmID, ngp.Secret("LM_CLIENT_SECRET"), os.Getenv("LM_ENV"))
		if err == nil {
			lv, err = newLive(c, *cache, *maxAge, "laga kraft")
		}
		if err != nil {
			log.Fatal(err)
		}
		log.Printf("plans: live from Lantmäteriet, cached in %s", *cache)
	} else {
		log.Printf("plans: static files in %s/data/plans (set LM_CLIENT_ID and LM_CLIENT_SECRET for all of Sweden)", *dir)
	}

	ai, err := newAIHandlerFromEnv(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	if ai.asker != nil {
		log.Printf("ai: Gemini assistant enabled")
	} else {
		log.Printf("ai: rule-based fallback only (set GEMINI_API_KEY or GEMINI_API_KEY_FILE to enable Gemini)")
	}

	if *build {
		if err := Build(*dir); err != nil {
			log.Fatal(err)
		}
	}

	http.HandleFunc("/api/ai/status", ai.handleStatus)
	http.HandleFunc("/api/ask", ai.handleAsk)
	http.HandleFunc("/api/ask/stream", ai.handleAskStream)

	fs := http.FileServer(http.Dir(*dir))
	http.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if lv != nil && lv.handle(w, r) {
			return
		}
		if strings.HasSuffix(r.URL.Path, ".wasm") {
			w.Header().Set("Content-Type", "application/wasm")
			// Serve a pre-compressed copy if there is one (the Docker image has).
			gz := filepath.Join(*dir, filepath.FromSlash(r.URL.Path)) + ".gz"
			if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
				if _, err := os.Stat(gz); err == nil {
					w.Header().Set("Content-Encoding", "gzip")
					w.Header().Set("Cache-Control", "no-cache")
					http.ServeFile(w, r, gz)
					return
				}
			}
		}
		w.Header().Set("Cache-Control", "no-cache")
		fs.ServeHTTP(w, r)
	}))
	log.Printf("serving %s on http://%s", *dir, *addr)
	log.Fatal(http.ListenAndServe(*addr, nil))
}

// Build compiles cmd/wasm into dir/wasm/app.wasm and copies wasm_exec.js.
func Build(dir string) error {
	out := filepath.Join(dir, "wasm", "app.wasm")
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	cmd := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w", "-o", out, "./cmd/wasm")
	cmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	log.Printf("building %s", out)
	if err := cmd.Run(); err != nil {
		return err
	}
	src := filepath.Join(runtime.GOROOT(), "lib", "wasm", "wasm_exec.js")
	if _, err := os.Stat(src); err != nil {
		src = filepath.Join(runtime.GOROOT(), "misc", "wasm", "wasm_exec.js")
	}
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "wasm", "wasm_exec.js"), b, 0o644)
}
