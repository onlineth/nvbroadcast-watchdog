package main

import (
	"log"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"nvbroadcast-watchdog/internal/logscan"
)

const (
	pollEvery    = 5 * time.Second
	startupGrace = 60 * time.Second // let Broadcast autostart at logon before launching it
	logSlack     = 30 * time.Second // renderer log is created just after the main process
	minGap       = 2 * time.Minute  // min time between restarts
	maxRestarts  = 3                // pause after this many within window
	window       = 15 * time.Minute
)

var patterns = []string{"Audio model running error", "Functionality failed, restart the app"}

type command int

const (
	cmdRestart command = iota
	cmdPause
	cmdResume
)

type watchdog struct {
	dry      bool
	started  time.Time
	scanner  logscan.Scanner
	failed   map[string]bool
	handled  map[string]bool
	restarts []time.Time
	paused   atomic.Bool
	cmds     chan command
}

func newWatchdog(dry bool) *watchdog {
	return &watchdog{
		dry:     dry,
		started: time.Now(),
		scanner: logscan.Scanner{Patterns: patterns},
		failed:  map[string]bool{},
		handled: map[string]bool{},
		cmds:    make(chan command, 4),
	}
}

var (
	statusMu sync.Mutex
	status   = "Watching"
)

func setStatus(s string) {
	statusMu.Lock()
	status = s
	statusMu.Unlock()
}

func getStatus() string {
	statusMu.Lock()
	defer statusMu.Unlock()
	return status
}

// run polls Broadcast and handles tray commands until the process exits.
func (w *watchdog) run() {
	for {
		w.tick()
		select {
		case c := <-w.cmds:
			w.handle(c)
		case <-time.After(pollEvery):
		}
	}
}

// send queues a command without blocking the tray thread.
func (w *watchdog) send(c command) {
	select {
	case w.cmds <- c:
	default:
	}
}

func (w *watchdog) handle(c command) {
	switch c {
	case cmdRestart:
		w.restartNow()
	case cmdPause:
		w.setPaused(true, "Paused")
		log.Printf("paused by user")
	case cmdResume:
		w.restarts = nil
		w.setPaused(false, "Watching")
		log.Printf("resumed by user")
	}
}

func (w *watchdog) setPaused(p bool, s string) {
	w.paused.Store(p)
	setStatus(s)
	setTrayPaused(p)
}

// restartNow is a manual restart: it skips rate limits and isn't counted.
func (w *watchdog) restartNow() {
	log.Printf("manual restart")
	if w.dry {
		log.Printf("dry run: would restart")
		return
	}
	w.relaunch("manual", "Restarted from the tray menu.", true)
}

// restart (re)launches Broadcast within rate limits; reports whether it acted.
func (w *watchdog) restart(reason string, kill bool) bool {
	now := time.Now()
	kept := w.restarts[:0]
	for _, t := range w.restarts {
		if now.Sub(t) < window {
			kept = append(kept, t)
		}
	}
	w.restarts = kept
	if n := len(w.restarts); n > 0 && now.Sub(w.restarts[n-1]) < minGap {
		return false
	}
	if len(w.restarts) >= maxRestarts {
		log.Printf("too many restarts; pausing")
		w.setPaused(true, "Paused: kept failing ("+now.Format("15:04")+")")
		notify("NVIDIA Broadcast keeps failing", "Restarted 3 times in 15 min. Watching is paused; resume it from the tray icon.", true)
		return false
	}
	log.Printf("Broadcast %s; restarting (kill=%v)", reason, kill)
	if w.dry {
		log.Printf("dry run: would restart")
		return true
	}
	w.restarts = append(w.restarts, now)
	w.relaunch(reason, "It "+reason+", so it was restarted automatically.", kill)
	return true
}

func (w *watchdog) relaunch(reason, body string, kill bool) {
	now := time.Now()
	if kill {
		pids, _ := broadcastPIDs()
		killAll(pids)
		for range 30 {
			if p, err := broadcastPIDs(); err == nil && len(p) == 0 {
				break
			}
			time.Sleep(time.Second)
		}
	}
	cmd := launchCmd()
	if err := launch(cmd); err != nil {
		log.Printf("launch %q: %v", cmd, err)
		setStatus("Launch failed at " + now.Format("15:04"))
		notify("NVIDIA Broadcast didn't start", err.Error(), true)
		return
	}
	log.Printf("launched %s", cmd)
	setStatus("Last restart " + now.Format("Jan 2 15:04") + " (" + reason + ")")
	notify("NVIDIA Broadcast restarted", body, false)
}

func (w *watchdog) tick() {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("panic: %v", r)
		}
	}()
	if w.paused.Load() {
		return
	}
	pids, err := broadcastPIDs()
	if err != nil {
		log.Printf("list processes: %v", err)
		return
	}
	if len(pids) == 0 {
		if time.Since(w.started) >= startupGrace {
			w.restart("wasn't running", false)
		}
		return
	}
	path := newestLog()
	if path == "" || w.handled[path] {
		return
	}
	birth, err := created(path)
	if err != nil {
		log.Printf("stat %s: %v", path, err)
		return
	}
	if started := earliestStart(pids); !started.IsZero() && birth.Before(started.Add(-logSlack)) {
		return // log belongs to an older instance
	}
	if !w.failed[path] {
		hit, err := w.scanner.Scan(path)
		if err != nil {
			log.Printf("scan %s: %v", path, err)
			return
		}
		if !hit {
			return
		}
		w.failed[path] = true
		log.Printf("failure found in %s", filepath.Base(path))
	}
	if w.restart("reported 'Functionality failed'", true) {
		w.handled[path] = true
	}
}
