package station

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var (
	activeLogger  *slog.Logger
	activeLogFile *os.File
	loggerMu      sync.Mutex
)

type consoleHandler struct {
	level slog.Leveler
	attrs []slog.Attr
	group string
}

func (h *consoleHandler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= h.level.Level()
}

func (h *consoleHandler) Handle(_ context.Context, r slog.Record) error {
	var sym, col string
	switch {
	case r.Level >= slog.LevelError:
		sym = "✗"
		col = ansiRed
	case r.Level >= slog.LevelWarn:
		sym = "!"
		col = "\033[93m"
	default:
		sym = "·"
		col = ""
	}

	prefix := ""
	if colorsSupported() && col != "" {
		prefix = col + sym + ansiReset
	} else {
		prefix = sym
	}

	msg := r.Message

	dur := ""
	testID := ""
	r.Attrs(func(a slog.Attr) bool {
		switch a.Key {
		case "duration":
			dur = a.Value.String()
		case "test_id":
			testID = a.Value.String()
		}
		return true
	})

	if testID != "" && dur != "" {
		fmt.Fprintf(os.Stdout, "  %s %-30s %s\n", prefix, msg, dur)
	} else if testID != "" {
		fmt.Fprintf(os.Stdout, "  %s %s\n", prefix, msg)
	} else {
		fmt.Fprintf(os.Stdout, "  %s %s\n", prefix, msg)
	}

	return nil
}

func (h *consoleHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &consoleHandler{level: h.level, attrs: append(h.attrs, attrs...), group: h.group}
}

func (h *consoleHandler) WithGroup(name string) slog.Handler {
	return &consoleHandler{level: h.level, attrs: h.attrs, group: name}
}

type multiHandler struct {
	handlers []slog.Handler
}

func (m *multiHandler) Enabled(ctx context.Context, level slog.Level) bool {
	for _, h := range m.handlers {
		if h.Enabled(ctx, level) {
			return true
		}
	}
	return false
}

func (m *multiHandler) Handle(ctx context.Context, r slog.Record) error {
	for _, h := range m.handlers {
		if h.Enabled(ctx, r.Level) {
			h.Handle(ctx, r)
		}
	}
	return nil
}

func (m *multiHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	handlers := make([]slog.Handler, len(m.handlers))
	for i, h := range m.handlers {
		handlers[i] = h.WithAttrs(attrs)
	}
	return &multiHandler{handlers: handlers}
}

func (m *multiHandler) WithGroup(name string) slog.Handler {
	handlers := make([]slog.Handler, len(m.handlers))
	for i, h := range m.handlers {
		handlers[i] = h.WithGroup(name)
	}
	return &multiHandler{handlers: handlers}
}

// InitLogger sets up the dual-output logger: JSON to temp file + clean text to console.
// The JSON file starts in a temp location; call SetLogFile to move it to the run directory.
func InitLogger(runDir string) *slog.Logger {
	loggerMu.Lock()
	defer loggerMu.Unlock()

	console := &consoleHandler{level: slog.LevelInfo}

	var f *os.File
	if runDir != "" {
		f = openLogFile(runDir)
	}
	if f == nil {
		var err error
		f, err = os.CreateTemp("", "run-*.jsonl")
		if err != nil {
			logger := slog.New(console)
			activeLogger = logger
			return logger
		}
	}
	activeLogFile = f

	json := slog.NewJSONHandler(f, &slog.HandlerOptions{Level: slog.LevelDebug})
	logger := slog.New(&multiHandler{handlers: []slog.Handler{console, json}})
	activeLogger = logger
	return logger
}

// SetLogFile moves the JSON log to the final run directory.
func SetLogFile(runDir string) {
	loggerMu.Lock()
	defer loggerMu.Unlock()

	if runDir == "" {
		return
	}

	destPath := filepath.Join(runDir, "run.jsonl")

	if activeLogFile != nil {
		tmpPath := activeLogFile.Name()
		activeLogFile.Close()

		if err := copyFile(tmpPath, destPath); err == nil {
			os.Remove(tmpPath)
		}
	}

	f, err := os.OpenFile(destPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	activeLogFile = f

	console := &consoleHandler{level: slog.LevelInfo}
	json := slog.NewJSONHandler(f, &slog.HandlerOptions{Level: slog.LevelDebug})
	activeLogger = slog.New(&multiHandler{handlers: []slog.Handler{console, json}})
}

func copyFile(src, dst string) error {
	in, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, in, 0644)
}

// CloseLogger flushes and closes the log file.
func CloseLogger() {
	loggerMu.Lock()
	defer loggerMu.Unlock()
	if activeLogFile != nil {
		activeLogFile.Close()
		activeLogFile = nil
	}
}

// Log returns the active logger, or a default no-op-safe one.
func Log() *slog.Logger {
	loggerMu.Lock()
	defer loggerMu.Unlock()
	if activeLogger != nil {
		return activeLogger
	}
	return slog.New(&consoleHandler{level: slog.LevelInfo})
}

func openLogFile(runDir string) *os.File {
	path := runDir + "/run.jsonl"
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return nil
	}
	return f
}

// LogWriter returns an io.Writer that writes each line as a slog record at the given level.
// Useful for redirecting subprocess output (BLE bridge, etc.) to structured logs.
func LogWriter(level slog.Level, attrs ...slog.Attr) io.Writer {
	return &slogWriter{level: level, attrs: attrs}
}

type slogWriter struct {
	level slog.Level
	attrs []slog.Attr
	buf   []byte
}

func (w *slogWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		idx := -1
		for i, b := range w.buf {
			if b == '\n' {
				idx = i
				break
			}
		}
		if idx < 0 {
			break
		}
		line := string(w.buf[:idx])
		w.buf = w.buf[idx+1:]
		if line == "" {
			continue
		}
		logger := Log()
		r := slog.NewRecord(time.Now(), w.level, line, 0)
		for _, a := range w.attrs {
			r.AddAttrs(a)
		}
		logger.Handler().Handle(context.Background(), r)
	}
	return len(p), nil
}
