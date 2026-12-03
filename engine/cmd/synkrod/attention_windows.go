//go:build windows

package main

// Mise au premier plan quand Synkro ouvre une fenêtre (question, avertissement)
// alors que l'utilisateur est dans un autre programme.

import (
	"log"
	"unsafe"
)

var (
	pGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	pGetWindowThreadPID  = user32.NewProc("GetWindowThreadProcessId")
	pAttachThreadInput   = user32.NewProc("AttachThreadInput")
	pBringWindowToTop    = user32.NewProc("BringWindowToTop")
	pSetWindowPos        = user32.NewProc("SetWindowPos")
	pFlashWindowEx       = user32.NewProc("FlashWindowEx")
	pGetCurrentThreadID  = kernel32.NewProc("GetCurrentThreadId")
)

type flashInfo struct {
	CbSize    uint32
	Hwnd      uintptr
	DwFlags   uint32
	UCount    uint32
	DwTimeout uint32
}

// attention montre la fenêtre et la passe devant les autres (sur le fil de la fenêtre).
func (s *winShell) attention(why string) {
	fg, _, _ := pGetForegroundWindow.Call()
	if fg == s.hwnd {
		return // déjà devant : rien à faire
	}
	s.showWindow() // la montre aussi si elle était réduite ou près de l'horloge
	// Windows refuse souvent SetForegroundWindow à un programme qui n'est pas au
	// premier plan : on s'attache un instant au fil de la fenêtre active.
	me, _, _ := pGetCurrentThreadID.Call()
	other, _, _ := pGetWindowThreadPID.Call(fg, 0)
	if fg != 0 && other != 0 && other != me {
		pAttachThreadInput.Call(me, other, 1)
		defer pAttachThreadInput.Call(me, other, 0)
	}
	const swpNoSize, swpNoMove, swpShow = 0x1, 0x2, 0x40
	pSetWindowPos.Call(s.hwnd, ^uintptr(0) /* HWND_TOPMOST */, 0, 0, 0, 0, swpNoSize|swpNoMove|swpShow)
	pSetWindowPos.Call(s.hwnd, ^uintptr(1) /* HWND_NOTOPMOST */, 0, 0, 0, 0, swpNoSize|swpNoMove|swpShow)
	pBringWindowToTop.Call(s.hwnd)
	pSetForeground.Call(s.hwnd)
	// l'icône clignote dans la barre des tâches tant que la fenêtre n'a pas la main
	fi := flashInfo{Hwnd: s.hwnd, DwFlags: 0x3 /* FLASHW_ALL */ | 0xC /* FLASHW_TIMERNOFG */}
	fi.CbSize = uint32(unsafe.Sizeof(fi))
	pFlashWindowEx.Call(uintptr(unsafe.Pointer(&fi)))
	log.Printf("fenêtre mise au premier plan : %s", why)
}
