// Command nvbroadcast-watchdog keeps NVIDIA Broadcast running and restarts it when it reports a failure.
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
)

// Set at build time via -ldflags "-X main.version=... -X main.commit=...".
var (
	version = "dev"
	commit  = "none"
)

func versionString() string {
	if version == "dev" {
		return "dev"
	}
	return "v" + version + " (" + commit + ")"
}

// attachConsole lets the GUI-subsystem exe print to the console it was started from.
func attachConsole() {
	if r, _, _ := kernel32.NewProc("AttachConsole").Call(^uintptr(0)); r == 0 { // ATTACH_PARENT_PROCESS
		return
	}
	if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stdout, os.Stderr = f, f
	}
}

func setupLog(stdout bool) {
	dir := filepath.Join(os.Getenv("LOCALAPPDATA"), "nvbroadcast-watchdog")
	os.MkdirAll(dir, 0o755)
	path := filepath.Join(dir, "watchdog.log")
	if fi, err := os.Stat(path); err == nil && fi.Size() > 1<<20 {
		os.Rename(path, path+".1")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	if stdout {
		log.SetOutput(io.MultiWriter(f, os.Stdout))
	} else {
		log.SetOutput(f)
	}
}

func main() {
	once := flag.Bool("once", false, "run one check and exit")
	dry := flag.Bool("dry-run", false, "detect only; never kill or launch")
	ver := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	if *ver || *once {
		attachConsole()
	}
	if *ver {
		fmt.Println("nvbroadcast-watchdog " + versionString())
		return
	}
	setupLog(*once)

	w := newWatchdog(*dry)
	if *once {
		w.tick()
		return
	}
	if !singleInstance() {
		log.Printf("already running; exiting")
		return
	}
	log.Printf("started %s (dry_run=%v)", versionString(), *dry)
	initAutostart()
	if err := initTray(w); err != nil {
		log.Printf("tray: %v", err)
	}
	go w.run()
	runMessageLoop()
	log.Printf("exiting")
}
