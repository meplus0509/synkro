//go:build windows

package vfs

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	ole "github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
)

// isLocked : fichier ouvert par un autre programme qui en interdit la lecture.
func isLocked(err error) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_LOCK_VIOLATION)
}

// splitVolume : « C:\Users\x » → (« C: », « \Users\x »). Disques locaux seulement.
func splitVolume(abs string) (string, string, error) {
	vol := filepath.VolumeName(abs)
	if len(vol) != 2 || vol[1] != ':' {
		return "", "", fmt.Errorf("instantané impossible pour %s (disque local seulement)", abs)
	}
	rest := abs[2:]
	if rest == "" {
		rest = `\`
	}
	return strings.ToUpper(vol), rest, nil
}

func elevated() bool { return windows.GetCurrentProcessToken().IsElevated() }

// withWMI ouvre root\cimv2 par COM (sans PowerShell) et appelle fn.
func withWMI(fn func(svc *ole.IDispatch) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err == nil {
		defer ole.CoUninitialize()
	} else if oe, ok := err.(*ole.OleError); ok && oe.Code() == 1 { // S_FALSE : déjà initialisé
		defer ole.CoUninitialize()
	} else {
		return err
	}
	unk, err := oleutil.CreateObject("WbemScripting.SWbemLocator")
	if err != nil {
		return err
	}
	defer unk.Release()
	loc, err := unk.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return err
	}
	defer loc.Release()
	v, err := oleutil.CallMethod(loc, "ConnectServer", ".", `root\cimv2`)
	if err != nil {
		return err
	}
	svc := v.ToIDispatch()
	defer svc.Release()
	return fn(svc)
}

func dispCall(d *ole.IDispatch, name string, args ...interface{}) (*ole.IDispatch, error) {
	v, err := oleutil.CallMethod(d, name, args...)
	if err != nil {
		return nil, fmt.Errorf("%s : %v", name, err)
	}
	return v.ToIDispatch(), nil
}

func dispProp(d *ole.IDispatch, name string) (*ole.VARIANT, error) {
	v, err := oleutil.GetProperty(d, name)
	if err != nil {
		return nil, fmt.Errorf("%s : %v", name, err)
	}
	return v, nil
}

// createShadow crée un instantané du disque (ex. « C: ») et renvoie son
// identifiant et son chemin (\\?\GLOBALROOT\Device\HarddiskVolumeShadowCopyN).
func createShadow(vol string) (id, dev string, err error) {
	if !elevated() {
		return "", "", errors.New("Synkro doit être lancé en tant qu'administrateur pour utiliser Volume Shadow Copy")
	}
	err = withWMI(func(svc *ole.IDispatch) error {
		cls, err := dispCall(svc, "Get", "Win32_ShadowCopy")
		if err != nil {
			return err
		}
		defer cls.Release()
		mv, err := dispProp(cls, "Methods_")
		if err != nil {
			return err
		}
		methods := mv.ToIDispatch()
		defer methods.Release()
		m, err := dispCall(methods, "Item", "Create")
		if err != nil {
			return err
		}
		defer m.Release()
		iv, err := dispProp(m, "InParameters")
		if err != nil {
			return err
		}
		inDef := iv.ToIDispatch()
		defer inDef.Release()
		in, err := dispCall(inDef, "SpawnInstance_")
		if err != nil {
			return err
		}
		defer in.Release()
		if _, err := oleutil.PutProperty(in, "Volume", vol+`\`); err != nil {
			return err
		}
		if _, err := oleutil.PutProperty(in, "Context", "ClientAccessible"); err != nil {
			return err
		}
		out, err := dispCall(cls, "ExecMethod_", "Create", in)
		if err != nil {
			return err
		}
		defer out.Release()
		rv, err := dispProp(out, "ReturnValue")
		if err != nil {
			return err
		}
		if r := fmt.Sprint(rv.Value()); r != "0" {
			return fmt.Errorf("code %s", r)
		}
		sv, err := dispProp(out, "ShadowID")
		if err != nil {
			return err
		}
		id = sv.ToString()
		s, err := dispCall(svc, "Get", "Win32_ShadowCopy.ID='"+id+"'")
		if err != nil {
			return err
		}
		defer s.Release()
		dv, err := dispProp(s, "DeviceObject")
		if err != nil {
			return err
		}
		dev = dv.ToString()
		return nil
	})
	if err == nil && dev == "" {
		err = errors.New("réponse inattendue")
	}
	if err != nil {
		return "", "", fmt.Errorf("création de l'instantané : %v", err)
	}
	return id, dev, nil
}

// deleteShadow supprime l'instantané créé par Synkro (et lui seul).
func deleteShadow(id string) error {
	return withWMI(func(svc *ole.IDispatch) error {
		s, err := dispCall(svc, "Get", "Win32_ShadowCopy.ID='"+id+"'")
		if err != nil {
			return err
		}
		defer s.Release()
		_, err = oleutil.CallMethod(s, "Delete_")
		return err
	})
}

// Elevated : lancé en administrateur ?
func Elevated() bool { return elevated() }
