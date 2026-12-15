package main

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

const (
	exeName    = "NVIDIA Broadcast.exe"
	defaultExe = `C:\Program Files\NVIDIA Corporation\NVIDIA Broadcast\NVIDIA Broadcast.exe`
	defaultCmd = `"` + defaultExe + `" --process-start-args --launch-hidden`
	runKey     = `Software\Microsoft\Windows\CurrentVersion\Run`
	logDir     = `C:\ProgramData\NVIDIA Corporation\NVIDIA Broadcast\logs`
	logGlob    = "NvBroadcastClientUI_Renderer_log_*.log"
)

func broadcastPIDs() ([]uint32, error) {
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer syscall.CloseHandle(snap)
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	var pids []uint32
	for err = syscall.Process32First(snap, &e); err == nil; err = syscall.Process32Next(snap, &e) {
		if strings.EqualFold(syscall.UTF16ToString(e.ExeFile[:]), exeName) {
			pids = append(pids, e.ProcessID)
		}
	}
	return pids, nil
}

// earliestStart returns the oldest start time among pids (zero if unknown).
func earliestStart(pids []uint32) time.Time {
	var t time.Time
	for _, pid := range pids {
		h, err := syscall.OpenProcess(0x1000, false, pid) // PROCESS_QUERY_LIMITED_INFORMATION
		if err != nil {
			continue
		}
		var c, e, k, u syscall.Filetime
		if syscall.GetProcessTimes(h, &c, &e, &k, &u) == nil {
			if s := time.Unix(0, c.Nanoseconds()); t.IsZero() || s.Before(t) {
				t = s
			}
		}
		syscall.CloseHandle(h)
	}
	return t
}

func killAll(pids []uint32) {
	for _, pid := range pids {
		h, err := syscall.OpenProcess(syscall.PROCESS_TERMINATE, false, pid)
		if err != nil {
			log.Printf("open %d: %v", pid, err)
			continue
		}
		if err := syscall.TerminateProcess(h, 1); err != nil {
			log.Printf("terminate %d: %v", pid, err)
		}
		syscall.CloseHandle(h)
	}
}

// launchCmd returns Broadcast's own autostart command line, or the default.
func launchCmd() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return defaultCmd
	}
	defer k.Close()
	if s, _, err := k.GetStringValue("NVIDIA Broadcast"); err == nil && s != "" {
		return s
	}
	return defaultCmd
}

func launch(cmdline string) error {
	exe := defaultExe
	if strings.HasPrefix(cmdline, `"`) {
		if i := strings.Index(cmdline[1:], `"`); i > 0 {
			exe = cmdline[1 : i+1]
		}
	}
	c := exec.Command(exe)
	c.Dir = filepath.Dir(exe)
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: cmdline, CreationFlags: 0x8 | syscall.CREATE_NEW_PROCESS_GROUP} // DETACHED_PROCESS
	if err := c.Start(); err != nil {
		return err
	}
	return c.Process.Release()
}

func created(path string) (time.Time, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return time.Time{}, err
	}
	return time.Unix(0, fi.Sys().(*syscall.Win32FileAttributeData).CreationTime.Nanoseconds()), nil
}

func newestLog() string {
	logs, _ := filepath.Glob(filepath.Join(logDir, logGlob))
	if len(logs) == 0 {
		return ""
	}
	sort.Strings(logs)
	return logs[len(logs)-1]
}
