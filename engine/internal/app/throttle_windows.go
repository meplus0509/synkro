package app

import (
	"log"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows 11 ralentit (EcoQoS, « mode efficacité ») un programme dont la fenêtre
// est réduite ou cachée : Synkro le refuse, pour que les copies gardent leur
// vitesse quand on réduit la fenêtre.
func init() {
	type powerThrottling struct{ Version, ControlMask, StateMask uint32 }
	const (
		processPowerThrottling = 4 // ProcessPowerThrottling
		throttleExecutionSpeed = 0x1
		throttleIgnoreTimerRes = 0x4
	)
	p := powerThrottling{Version: 1, ControlMask: throttleExecutionSpeed | throttleIgnoreTimerRes, StateMask: 0}
	proc := windows.NewLazySystemDLL("kernel32.dll").NewProc("SetProcessInformation")
	if proc.Find() != nil {
		return // Windows trop ancien : rien à faire
	}
	if r, _, err := proc.Call(uintptr(windows.CurrentProcess()), processPowerThrottling, uintptr(unsafe.Pointer(&p)), unsafe.Sizeof(p)); r == 0 {
		log.Printf("mode efficacité : impossible de le refuser : %v", err)
	}
}
