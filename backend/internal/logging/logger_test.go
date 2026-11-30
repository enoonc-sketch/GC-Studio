package logging

import (
	"os"
	"strings"
	"testing"
)

func TestLoggerLevelsAndFileWrite(t *testing.T) {
	dir := t.TempDir()
	lg, err := New(dir, "WARN")
	if err != nil {
		t.Fatalf("New logger failed: %v", err)
	}

	lg.Debugf("debug hidden")
	lg.Infof("info hidden")
	lg.Warnf("warn visible %d", 1)
	lg.Errorf("error visible %s", "boom")

	if err := lg.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	content, err := os.ReadFile(lg.LogPath())
	if err != nil {
		t.Fatalf("read log file failed: %v", err)
	}
	text := string(content)
	if strings.Contains(text, "debug hidden") || strings.Contains(text, "info hidden") {
		t.Fatalf("unexpected lower-level logs present: %s", text)
	}
	if !strings.Contains(text, "[WARN] warn visible 1") || !strings.Contains(text, "[ERROR] error visible boom") {
		t.Fatalf("expected WARN and ERROR entries, got: %s", text)
	}
}
