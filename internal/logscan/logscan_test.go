package logscan

import (
	"os"
	"path/filepath"
	"testing"
)

var patterns = []string{"Audio model running error", "Functionality failed, restart the app"}

func TestFixtures(t *testing.T) {
	for name, want := range map[string]bool{"failure.log": true, "healthy.log": false} {
		s := &Scanner{Patterns: patterns}
		got, err := s.Scan(filepath.Join("testdata", name))
		if err != nil || got != want {
			t.Errorf("%s: got %v, %v; want %v", name, got, err, want)
		}
	}
}

func TestSplitAcrossReads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "r.log")
	s := &Scanner{Patterns: patterns}
	write := func(data string, flag int) {
		f, err := os.OpenFile(path, flag|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		f.WriteString(data)
		f.Close()
	}
	write("ok\nAudio model run", os.O_TRUNC)
	if hit, _ := s.Scan(path); hit {
		t.Fatal("early hit")
	}
	write("ning error\n", os.O_APPEND)
	if hit, _ := s.Scan(path); !hit {
		t.Fatal("missed pattern split across reads")
	}
	write("x", os.O_TRUNC) // truncation restarts from the beginning
	if hit, _ := s.Scan(path); hit {
		t.Fatal("hit after truncation")
	}
}
