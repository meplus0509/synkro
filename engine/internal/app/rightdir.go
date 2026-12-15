package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"synkro/internal/vfs"
)

// createRight crée le dossier de droite d'une tâche s'il n'existe pas (option
// CreateRight) ; sert aussi à recréer le dossier de gauche avant une restauration. Le lecteur, la clé ou le serveur doit être présent : seul le
// dossier lui-même (et ses parents manquants) est créé. Renvoie le dossier créé
// ("" s'il existait déjà).
func createRight(e Endpoint) (string, error) {
	switch e.Type {
	case "local", "usb":
		dir, err := e.Resolve()
		if err != nil {
			return "", err
		}
		if dir == "" {
			return "", errors.New("dossier non indiqué")
		}
		if _, err := os.Stat(dir); err == nil {
			return "", nil
		} else if !os.IsNotExist(err) {
			return "", err
		}
		root := filepath.VolumeName(dir) + string(filepath.Separator)
		if _, err := os.Stat(root); err != nil {
			return "", fmt.Errorf("lecteur %s absent", root)
		}
		return dir, os.MkdirAll(dir, 0o755)
	case "sftp":
		if e.SFTP == nil {
			return "", nil
		}
		full, made, err := vfs.MkdirSFTP(*e.SFTP, e.SFTP.Path)
		if err != nil || !made {
			return "", err
		}
		return full, nil
	}
	return "", nil
}

// endpointMissing : vrai si le dossier local (ou de la clé, branchée) n'existe pas.
// Lecteur ou clé absents, SFTP : faux (l'ouverture donnera son propre message).
func endpointMissing(e Endpoint) (string, bool) {
	if e.Type != "local" && e.Type != "usb" {
		return "", false
	}
	dir, err := e.Resolve()
	if err != nil || dir == "" {
		return "", false
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		return dir, false
	}
	root := filepath.VolumeName(dir) + string(filepath.Separator)
	if _, err := os.Stat(root); err != nil {
		return dir, false
	}
	return dir, true
}

// validDirName : nom de nouveau dossier acceptable (Windows compris).
func validDirName(n string) error {
	n = strings.TrimSpace(n)
	switch {
	case n == "" || n == "." || n == "..":
		return errors.New("nom de dossier vide ou invalide")
	case strings.ContainsAny(n, `\/:*?"<>|`):
		return errors.New(`un nom de dossier ne peut pas contenir \ / : * ? " < > |`)
	case strings.HasSuffix(n, ".") || len(n) > 200:
		return errors.New("nom de dossier invalide")
	}
	return nil
}
