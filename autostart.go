package main

import (
	"log"
	"os"

	"golang.org/x/sys/windows/registry"
)

const (
	autostartName = "nvbroadcast-watchdog"
	appKey        = `Software\nvbroadcast-watchdog`
)

func exePath() string {
	p, _ := os.Executable()
	return p
}

func autostartEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(autostartName)
	return err == nil
}

func setAutostart(on bool) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		return k.DeleteValue(autostartName)
	}
	return k.SetStringValue(autostartName, `"`+exePath()+`"`)
}

// initAutostart enables autostart on first run and keeps the registered path current.
func initAutostart() {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, appKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		log.Printf("autostart: %v", err)
		return
	}
	defer k.Close()
	if _, _, err := k.GetIntegerValue("Initialized"); err != nil {
		k.SetDWordValue("Initialized", 1) // marker so unticking autostart sticks
		if err := setAutostart(true); err != nil {
			log.Printf("autostart: %v", err)
		}
		return
	}
	if autostartEnabled() {
		setAutostart(true) // refresh path if the exe moved
	}
}
