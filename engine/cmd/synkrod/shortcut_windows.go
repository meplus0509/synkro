//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	ole "github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"

	"golang.org/x/sys/windows"

	"synkro/internal/app"
)

func init() {
	app.CreateShortcut = createShortcut
	app.ShortcutPath = shortcutPath
}

// shortcutPath : chemin de « Synkro.lnk » sur le bureau ou dans le menu Démarrer.
func shortcutPath(where string) (string, error) {
	id := windows.FOLDERID_Desktop
	if where == "startmenu" {
		id = windows.FOLDERID_Programs
	}
	dir, err := windows.KnownFolderPath(id, windows.KF_FLAG_DEFAULT)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "Synkro.lnk"), nil
}

// createShortcut crée « Synkro.lnk » sur le bureau (dossier Bureau réel, même
// redirigé vers OneDrive) ou dans le menu Démarrer (where = "startmenu"),
// par l'objet COM WScript.Shell (sans PowerShell).
func createShortcut(where string) (string, error) {
	p, err := shortcutPath(where)
	if err != nil {
		return "", err
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err == nil {
		defer ole.CoUninitialize()
	} else if oe, ok := err.(*ole.OleError); ok && oe.Code() == 1 {
		defer ole.CoUninitialize()
	} else {
		return "", err
	}
	fail := func(err error) (string, error) { return "", fmt.Errorf("création du raccourci : %v", err) }
	unk, err := oleutil.CreateObject("WScript.Shell")
	if err != nil {
		return fail(err)
	}
	defer unk.Release()
	sh, err := unk.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return fail(err)
	}
	defer sh.Release()
	v, err := oleutil.CallMethod(sh, "CreateShortcut", p)
	if err != nil {
		return fail(err)
	}
	lnk := v.ToIDispatch()
	defer lnk.Release()
	for k, val := range map[string]string{"TargetPath": exe, "WorkingDirectory": filepath.Dir(exe), "IconLocation": exe + ",0", "Description": "Synkro"} {
		if _, err := oleutil.PutProperty(lnk, k, val); err != nil {
			return fail(err)
		}
	}
	if _, err := oleutil.CallMethod(lnk, "Save"); err != nil {
		return fail(err)
	}
	return p, nil
}
