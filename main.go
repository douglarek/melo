package main

import (
	"io"
	"log/slog"
	"os"

	"github.com/douglarek/melo/internal/app"
)

func newLogger(w io.Writer) *slog.Logger {
	level := slog.LevelInfo
	if os.Getenv("MELO_DEBUG") != "" {
		level = slog.LevelDebug
	}
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: level}))
}

func main() {
	slog.SetDefault(newLogger(os.Stderr))
	if err := app.Run(); err != nil {
		slog.Error("melo stopped", "error", err)
		os.Exit(1)
	}
}
