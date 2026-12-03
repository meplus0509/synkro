//go:build windows

package main

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"

	"synkro/internal/app"
)

func init() { app.RestartElevated = restartElevated }

// relaunchElevated relance Synkro en administrateur (fenêtre d'autorisation de
// Windows). Le dossier de données est passé explicitement : un compte
// administrateur différent n'a pas le même %APPDATA%.
func relaunchElevated(dir string, extra ...string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	args := append([]string{"window", "--elevated", "--data", dir}, extra...)
	if startupLaunch {
		args = append(args, "--startup")
	}
	q := make([]string, len(args))
	for i, a := range args {
		q[i] = syscall.EscapeArg(a)
	}
	verb, _ := syscall.UTF16PtrFromString("runas")
	file, _ := syscall.UTF16PtrFromString(exe)
	params, _ := syscall.UTF16PtrFromString(strings.Join(q, " "))
	cwd, _ := syscall.UTF16PtrFromString(filepath.Dir(exe))
	return windows.ShellExecute(0, verb, file, params, cwd, windows.SW_SHOWNORMAL)
}

// elevateAtStart : « Copier les fichiers verrouillés » ou « Instantané » cochés
// et Synkro lancé sans les droits d'administrateur → on se relance en
// administrateur. Vrai si l'instance administrateur a démarré (celle-ci s'arrête).
func elevateAtStart(dir string) bool {
	if !app.WantsElevation(dir) || app.IsElevated() {
		return false
	}
	err := relaunchElevated(dir)
	if err == nil {
		return true
	}
	if errors.Is(err, windows.ERROR_CANCELLED) {
		app.ElevationRefused = "refusé dans la fenêtre d'autorisation de Windows"
	} else {
		app.ElevationRefused = err.Error()
	}
	return false
}

// restartElevated : depuis les Options, relance en administrateur puis ferme
// cette fenêtre (la nouvelle instance attend que celle-ci libère les données).
func restartElevated(dir string, extra ...string) error {
	if err := relaunchElevated(dir, append([]string{"--wait-lock"}, extra...)...); err != nil {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return errors.New("droits d'administrateur refusés dans la fenêtre de Windows")
		}
		return err
	}
	log.Printf("relance de Synkro en administrateur : fenêtre fermée, la nouvelle prend le relais")
	go func() {
		time.Sleep(300 * time.Millisecond)
		if s := theShell; s != nil {
			s.w.Dispatch(s.quit)
		}
	}()
	return nil
}
