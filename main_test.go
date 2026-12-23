package main

import (
	"context"
	"io"
	"log/slog"
	"testing"
)

func TestLoggerLevel(t *testing.T) {
	t.Setenv("MELO_DEBUG", "")
	if newLogger(io.Discard).Enabled(context.Background(), slog.LevelDebug) {
		t.Fatal("debug logging is enabled without MELO_DEBUG")
	}

	t.Setenv("MELO_DEBUG", "1")
	if !newLogger(io.Discard).Enabled(context.Background(), slog.LevelDebug) {
		t.Fatal("debug logging is not enabled with MELO_DEBUG")
	}
}
