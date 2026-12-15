// Package logscan incrementally scans a growing log file for failure patterns.
package logscan

import (
	"io"
	"os"
	"strings"
)

// FailurePatterns are the lines NVIDIA Broadcast logs when its audio effects fail.
var FailurePatterns = []string{"Audio model running error", "Functionality failed, restart the app"}

// Scanner remembers its read offset so each Scan only reads new bytes.
type Scanner struct {
	Patterns []string
	path     string
	pos      int64
	tail     []byte // end of the previous read, so patterns split across reads still match
}

// Scan reads new bytes of path and reports whether any pattern appears.
func (s *Scanner) Scan(path string) (bool, error) {
	if path != s.path {
		s.path, s.pos, s.tail = path, 0, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return false, err
	}
	if fi.Size() < s.pos {
		s.pos, s.tail = 0, nil // truncated
	}
	if _, err := f.Seek(s.pos, io.SeekStart); err != nil {
		return false, err
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return false, err
	}
	s.pos += int64(len(data))
	buf := string(append(s.tail, data...))
	keep := 0
	for _, p := range s.Patterns {
		keep = max(keep, len(p)-1)
	}
	keep = min(keep, len(buf))
	s.tail = []byte(buf[len(buf)-keep:])
	for _, p := range s.Patterns {
		if strings.Contains(buf, p) {
			return true, nil
		}
	}
	return false, nil
}
