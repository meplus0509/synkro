//go:build windows

package main

import (
	"errors"
	"os"
	"strings"

	"golang.org/x/sys/windows/registry"

	"synkro/internal/app"
)

// Lancement de Synkro à l'ouverture de session : valeur « Synkro » de la clé Run
// de l'utilisateur. Synkro démarre alors réduit (près de l'horloge si l'icône y est).
const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func init() {
	app.AutostartGet = autostartGet
	app.AutostartSet = autostartSet
}

func autostartCmd() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return `"` + exe + `" window --startup`, nil
}

// autostartGet : vrai si la clé Run lance ce Synkro-ci (même exécutable).
func autostartGet() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue("Synkro")
	exe, e2 := os.Executable()
	return err == nil && e2 == nil && strings.Contains(strings.ToLower(v), strings.ToLower(exe))
}

func autostartSet(on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		if err := k.DeleteValue("Synkro"); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	}
	cmd, err := autostartCmd()
	if err != nil {
		return err
	}
	return k.SetStringValue("Synkro", cmd)
}
