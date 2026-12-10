package archive

import (
	"strings"
	"sync"
)

// logRing keeps the most recent N log lines in memory so the web UI can show
// them. On Android the process has no visible stdout, so without this ring the
// operator can never see what the archive is doing in the background — which
// is exactly why "image duplicated on forward" was undiagnosable before.
type logRing struct {
	mu    sync.Mutex
	lines []string
	max   int
}

func newLogRing(max int) *logRing {
	if max <= 0 {
		max = 5000
	}
	return &logRing{lines: make([]string, 0, max), max: max}
}

// Write implements io.Writer for slog. Text handler emits one line per call,
// JSON handler emits one object per call; both may or may not end in a newline.
func (r *logRing) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, line := range strings.Split(string(p), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" {
			continue
		}
		r.lines = append(r.lines, line)
		if len(r.lines) > r.max {
			r.lines = r.lines[len(r.lines)-r.max:]
		}
	}
	return len(p), nil
}

// Lines returns a copy of the buffered lines, oldest first.
func (r *logRing) Lines() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.lines))
	copy(out, r.lines)
	return out
}

// Clear drops the buffer.
func (r *logRing) Clear() {
	r.mu.Lock()
	r.lines = r.lines[:0]
	r.mu.Unlock()
}