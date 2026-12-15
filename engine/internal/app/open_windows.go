//go:build windows

package app

import (
	"errors"
	"os/exec"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

// openLocal ouvre un fichier avec son application (ou le montre dans l'explorateur).
func openLocal(p string, reveal bool) error {
	if reveal {
		// un guillemet (impossible dans un nom Windows) fermerait l'argument de la
		// ligne de commande : refusé
		if strings.ContainsRune(p, '"') {
			return errors.New("chemin invalide")
		}
		cmd := exec.Command("explorer.exe")
		// explorer attend « /select,"chemin" » tel quel
		cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + p + `"`}
		return cmd.Start()
	}
	return shellOpen(p)
}

// shellOpen ouvre un fichier ou une adresse comme un double-clic (ShellExecute « open »).
func shellOpen(p string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	file, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL)
}

// ShellOpen : ouverture Windows (ShellExecute), pour cmd/synkrod.
var ShellOpen = shellOpen
