package vfs

import (
	"errors"
	"syscall"
)

// Hint ajoute une explication aux erreurs Windows peu parlantes.
func Hint(err error) string {
	var en syscall.Errno
	if !errors.As(err, &en) {
		return ""
	}
	switch uint32(en) {
	case 1117: // ERROR_IO_DEVICE
		return " — erreur d'entrée/sortie : le plus souvent un antivirus qui bloque ou met le fichier en quarantaine, un fichier OneDrive non téléchargé, ou un disque défaillant"
	case 225: // ERROR_VIRUS_INFECTED
		return " — fichier bloqué par l'antivirus"
	case 362, 389: // fichier dans le cloud non disponible
		return " — fichier stocké seulement dans le cloud (OneDrive…) : à télécharger d'abord"
	}
	return ""
}

// IsDeviceGone : erreur Windows d'un disque ou d'une clé qui ne répond plus
// (délai du sémaphore dépassé, périphérique débranché ou pas prêt).
func IsDeviceGone(err error) bool {
	var en syscall.Errno
	if !errors.As(err, &en) {
		return false
	}
	switch uint32(en) {
	case 121, // ERROR_SEM_TIMEOUT
		1167, // ERROR_DEVICE_NOT_CONNECTED
		55,   // ERROR_DEV_NOT_EXIST
		21,   // ERROR_NOT_READY
		31:   // ERROR_GEN_FAILURE
		return true
	}
	return false
}
