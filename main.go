package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"
)

//go:embed all:site
var siteFS embed.FS

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func envInt(k string, d int) int {
	if v, err := strconv.Atoi(os.Getenv(k)); err == nil {
		return v
	}
	return d
}

// version is the single product version: the MCP serverInfo, the agent card and the published files must all equal it (see version_test.go).
const version = "0.5.1"

func main() {
	cfg := Config{
		Addr:        env("ONDORIO_ADDR", ":8080"),
		DB:          env("ONDORIO_DB", "/data/ondorio.db"),
		Origin:      env("ONDORIO_ORIGIN", "https://ondorio.com"),
		MinN:        envInt("ONDORIO_MIN_N", 3),
		CacheSecs:   envInt("ONDORIO_CACHE_SECS", 60),
		TrustProxy:  env("ONDORIO_TRUST_PROXY", "false") == "true",
		AdminToken:  env("ONDORIO_ADMIN_TOKEN", ""),
		TrafficDays: envInt("ONDORIO_TRAFFIC_DAYS", 90),
		GSCToken:    env("ONDORIO_GSC_TOKEN", ""),
		GSCFile:     env("ONDORIO_GSC_FILE", ""),
		GAID:        env("ONDORIO_GA_ID", ""),
	}
	st, err := openStore(cfg.DB)
	if err != nil {
		log.Fatal(err)
	}
	site, _ := fs.Sub(siteFS, "site")
	app := newServer(cfg, st)
	if sg, err := loadSigner(cfg.DB); err != nil {
		log.Printf("response signing disabled: %v", err)
	} else {
		app.sign = sg
		log.Printf("response signing key id %s", sg.kid)
	}
	go app.rec.run(cfg.TrafficDays)
	if cfg.AdminToken == "" {
		log.Print("admin view disabled (set ONDORIO_ADMIN_TOKEN to enable /admin)")
	}
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           app.routes(site),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("ondorio listening on %s (db %s, min_n %d)", cfg.Addr, cfg.DB, cfg.MinN)
	log.Fatal(srv.ListenAndServe())
}
