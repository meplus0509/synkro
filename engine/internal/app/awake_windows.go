package app

import (
	"log"
	"runtime"

	"golang.org/x/sys/windows"
)

// SetThreadExecutionState vaut pour le fil (thread) qui l'appelle : un fil
// réservé garde la demande tant que des passages sont en cours.
func init() {
	proc := windows.NewLazySystemDLL("kernel32.dll").NewProc("SetThreadExecutionState")
	const (
		esSystemRequired = 0x00000001
		esContinuous     = 0x80000000
	)
	ch := make(chan bool)
	started := false
	awakeSet = func(on bool) {
		if !started {
			started = true
			go func() {
				runtime.LockOSThread()
				for on := range ch {
					flags := uintptr(esContinuous)
					if on {
						flags |= esSystemRequired
					}
					if r, _, err := proc.Call(flags); r == 0 {
						log.Printf("mise en veille : SetThreadExecutionState impossible : %v", err)
					} else if on {
						Debugf("mise en veille bloquée pendant la synchronisation")
					} else {
						Debugf("mise en veille de nouveau permise")
					}
				}
			}()
		}
		ch <- on
	}
}
