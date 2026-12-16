//go:build windows

package main

import (
	"errors"
	"log"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"

	"synkro/internal/app"
)

func init() { app.RunInstaller = runInstaller }

// runInstaller lance l'installateur téléchargé (Windows demande l'autorisation
// d'administrateur), puis ferme Synkro pour que ses fichiers puissent être remplacés.
func runInstaller(path, args string) error {
	if theShell == nil {
		return errors.New("fenêtre Synkro absente")
	}
	verb, _ := windows.UTF16PtrFromString("open")
	file, _ := windows.UTF16PtrFromString(path)
	params, _ := windows.UTF16PtrFromString(args)
	dir, _ := windows.UTF16PtrFromString(filepath.Dir(path))
	if err := windows.ShellExecute(0, verb, file, params, dir, windows.SW_SHOWNORMAL); err != nil {
		return err
	}
	log.Printf("mise à jour : installateur lancé, fermeture de Synkro")
	go func() {
		time.Sleep(500 * time.Millisecond)
		if s := theShell; s != nil {
			s.w.Dispatch(s.quit)
		}
	}()
	return nil
}
