package server

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"gratia/internal/db"
	"gratia/internal/storage"
)

// bannerContentWidth is the visible width (in runes) of each row between the
// side bars. Tweak with care: must be wide enough to fit the longest line
// (currently the "Version" row) without truncation.
const bannerContentWidth = 63

func padBannerLine(content string) string {
	w := utf8.RuneCountInString(content)
	if w >= bannerContentWidth {
		return content
	}
	return content + strings.Repeat(" ", bannerContentWidth-w)
}

func bannerRow(content string) string {
	return "│ " + padBannerLine(content) + " │"
}

func bannerSeparator(left, mid, right string) string {
	return left + strings.Repeat(mid, bannerContentWidth+2) + right
}

// printStartupBanner writes a multi-line welcome box to stdout summarising
// the running build, the URLs a developer typically needs, and the boot
// time. Called from Run() right after subsystems are up and before
// http.ListenAndServe blocks.
func printStartupBanner(addr string, startedAt time.Time) {
	version := strings.TrimSpace(os.Getenv("GRATIA_VERSION"))
	if version == "" {
		version = strings.TrimSpace(os.Getenv("APP_VERSION"))
	}
	if version == "" {
		version = "dev"
	}

	commit := strings.TrimSpace(os.Getenv("GIT_SHA"))
	if commit == "" {
		commit = strings.TrimSpace(os.Getenv("GIT_COMMIT"))
	}
	buildDate := strings.TrimSpace(os.Getenv("BUILD_DATE"))

	env := strings.ToLower(strings.TrimSpace(os.Getenv("GRATIA_ENV")))
	if env == "" {
		env = strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV")))
	}
	isDev := env == "dev" || env == "development" || version == "dev"

	header := "GratiaMesh v2  ·  " + version
	meta := make([]string, 0, 2)
	if commit != "" {
		meta = append(meta, "commit "+commit)
	}
	if buildDate != "" {
		meta = append(meta, buildDate)
	}
	if len(meta) > 0 {
		header += " (" + strings.Join(meta, " · ") + ")"
	}

	port := strings.TrimPrefix(addr, ":")
	listen := "http://0.0.0.0:" + port
	local := "http://localhost:" + port
	if isDev {
		local = "http://localhost:4321"
	}

	elapsed := time.Since(startedAt).Round(10 * time.Millisecond)

	pingCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	dbOK := db.Available(pingCtx)
	cancel()
	storageOK := storage.Status() == "ok" || storage.Status() == "disabled"

	rows := []string{
		bannerSeparator("┌", "─", "┐"),
		bannerRow(header),
		bannerSeparator("├", "─", "┤"),
		bannerRow("Listening   →  " + listen),
		bannerRow("UI          →  " + local + "/"),
		bannerRow("API docs    →  " + local + "/docs"),
		bannerRow("Health      →  " + local + "/health"),
		bannerRow("Version     →  " + local + "/api/v1/version"),
	}

	if isDev {
		rows = append(rows,
			bannerSeparator("├", "─", "┤"),
			bannerRow("DEV MODE — Quick commands"),
			bannerRow("  make dev        → restart stack"),
			bannerRow("  make dev-down   → stop containers"),
			bannerRow("  make psql       → open PostgreSQL CLI"),
			bannerRow("  make logs-tail  → tail container logs"),
			bannerRow("  make test       → run Go tests"),
			bannerRow("  make build      → build binary"),
			bannerRow("Login: root / root  ·  Docs: "+local+"/docs"),
		)
	}

	rows = append(rows,
		bannerSeparator("├", "─", "┤"),
		bannerRow(fmt.Sprintf("database: %s   storage: %s   jobs: deferred",
			bannerDepStatus(dbOK), bannerDepStatus(storageOK))),
		bannerRow(fmt.Sprintf("ready in %s  ·  press Ctrl+C to stop", elapsed)),
		bannerSeparator("└", "─", "┘"),
	)

	fmt.Fprintln(os.Stdout)
	for _, r := range rows {
		fmt.Fprintln(os.Stdout, r)
	}
	fmt.Fprintln(os.Stdout)
}

func bannerDepStatus(ok bool) string {
	if ok {
		return "ok"
	}
	return "degraded"
}
