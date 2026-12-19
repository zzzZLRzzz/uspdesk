package logging

import (
	"bytes"
	"context"
	"log/slog"
	"testing"
	"time"
)

func TestHandlerFormat(t *testing.T) {
	var buf bytes.Buffer
	ts := time.Date(2026, 12, 17, 22, 35, 19, 856_000_000, time.Local)
	rec := slog.NewRecord(ts, slog.LevelInfo, "mock agent connected", 0)
	rec.AddAttrs(
		slog.String("endpoint", "self::mock-cpe-001"),
		slog.String("controller", "uuid::b7eae492-4a28-4d4e-b928-3e28894ac3af"),
		slog.String("url", "ws://127.0.0.1:8090/usp"),
	)
	h := NewHandler(&buf, slog.LevelInfo)
	if err := h.Handle(context.Background(), rec); err != nil {
		t.Fatal(err)
	}
	want := "2026-12-17T22:35:19.856 INFO \"mock agent connected\" endpoint=self::mock-cpe-001 controller=uuid::b7eae492-4a28-4d4e-b928-3e28894ac3af url=ws://127.0.0.1:8090/usp\n"
	if buf.String() != want {
		t.Fatalf("log format mismatch:\n got: %q\nwant: %q", buf.String(), want)
	}
}

func TestHandlerQuotesValuesWithSpaces(t *testing.T) {
	var buf bytes.Buffer
	ts := time.Date(2026, 12, 17, 22, 35, 19, 0, time.UTC).In(time.Local)
	rec := slog.NewRecord(ts, slog.LevelWarn, "msg", 0)
	rec.AddAttrs(slog.String("err", "dial failed: no route"), slog.Int("count", 3))
	h := NewHandler(&buf, slog.LevelWarn)
	if err := h.Handle(context.Background(), rec); err != nil {
		t.Fatal(err)
	}
	want := ts.Format("2006-01-02T15:04:05.000") + " WARN \"msg\" err=\"dial failed: no route\" count=3\n"
	if buf.String() != want {
		t.Fatalf("log format mismatch:\n got: %q\nwant: %q", buf.String(), want)
	}
}

func TestHandlerEnabledLevel(t *testing.T) {
	h := NewHandler(&bytes.Buffer{}, slog.LevelInfo)
	if h.Enabled(context.Background(), slog.LevelDebug) {
		t.Fatal("debug must be disabled at info level")
	}
	if !h.Enabled(context.Background(), slog.LevelError) {
		t.Fatal("error must be enabled at info level")
	}
}
