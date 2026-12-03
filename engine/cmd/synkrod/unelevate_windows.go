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
	"unsafe"

	"golang.org/x/sys/windows"

	"synkro/internal/app"
)

func init() { app.RestartNormal = restartNormal }

// launchUnelevated démarre Synkro sans les droits d'administrateur, avec le jeton
// du bureau Windows (explorer.exe), comme un double-clic dans l'explorateur.
func launchUnelevated(args []string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	user32 := windows.NewLazySystemDLL("user32.dll")
	shell, _, _ := user32.NewProc("GetShellWindow").Call()
	if shell == 0 {
		return errors.New("bureau Windows introuvable")
	}
	var pid uint32
	user32.NewProc("GetWindowThreadProcessId").Call(shell, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return errors.New("processus du bureau introuvable")
	}
	proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(proc)
	var tok windows.Token
	if err := windows.OpenProcessToken(proc, windows.TOKEN_DUPLICATE, &tok); err != nil {
		return err
	}
	defer tok.Close()
	var dup windows.Token
	if err := windows.DuplicateTokenEx(tok, windows.TOKEN_QUERY|windows.TOKEN_DUPLICATE|windows.TOKEN_ASSIGN_PRIMARY|windows.TOKEN_ADJUST_DEFAULT|windows.TOKEN_ADJUST_SESSIONID,
		nil, windows.SecurityImpersonation, windows.TokenPrimary, &dup); err != nil {
		return err
	}
	defer dup.Close()
	q := []string{syscall.EscapeArg(exe)}
	for _, a := range args {
		q = append(q, syscall.EscapeArg(a))
	}
	cmd, _ := syscall.UTF16PtrFromString(strings.Join(q, " "))
	app16, _ := syscall.UTF16PtrFromString(exe)
	cwd, _ := syscall.UTF16PtrFromString(filepath.Dir(exe))
	var si windows.StartupInfo
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi windows.ProcessInformation
	r, _, e := windows.NewLazySystemDLL("advapi32.dll").NewProc("CreateProcessWithTokenW").Call(
		uintptr(dup), 0, uintptr(unsafe.Pointer(app16)), uintptr(unsafe.Pointer(cmd)), 0, 0,
		uintptr(unsafe.Pointer(cwd)), uintptr(unsafe.Pointer(&si)), uintptr(unsafe.Pointer(&pi)))
	if r == 0 {
		return e
	}
	windows.CloseHandle(pi.Thread)
	windows.CloseHandle(pi.Process)
	return nil
}

// restartNormal : relance Synkro sans les droits d'administrateur (fin d'une
// relance temporaire pour un fichier verrouillé), puis ferme cette fenêtre.
func restartNormal(dir string) error {
	if err := launchUnelevated([]string{"window", "--wait-lock", "--data", dir}); err != nil {
		return err
	}
	log.Printf("relance de Synkro en mode normal (sans droits d'administrateur) : fenêtre fermée, la nouvelle prend le relais")
	go func() {
		time.Sleep(300 * time.Millisecond)
		if s := theShell; s != nil {
			s.w.Dispatch(s.quit)
		}
	}()
	return nil
}
