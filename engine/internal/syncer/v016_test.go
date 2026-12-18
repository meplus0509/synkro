package syncer

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"synkro/internal/vfs"
)

// deadFS : chaque lecture échoue comme une clé USB qui ne répond plus (ERROR_SEM_TIMEOUT).
type deadFS struct{ *vfs.Local }

func (f *deadFS) Open(p string) (io.ReadCloser, error) {
	return nil, &os.PathError{Op: "open", Path: p, Err: syscall.Errno(121)}
}

func TestHaltWhenDeviceDead(t *testing.T) {
	old := DeviceErrLimit
	DeviceErrLimit = 5
	defer func() { DeviceErrLimit = old }()
	l, r := t.TempDir(), t.TempDir()
	for i := 0; i < 60; i++ {
		os.WriteFile(filepath.Join(l, fmt.Sprintf("f%02d.txt", i)), []byte("x"), 0o644)
	}
	L0, _ := vfs.NewLocal(l)
	L := &deadFS{L0}
	R, _ := vfs.NewLocal(r)
	halts := 0
	opt := Options{Mode: Mirror, Parallel: 1, OnHalt: func(string) { halts++ }}
	ls, _ := Scan(context.Background(), L0, nil, nil)
	rs, _ := Scan(context.Background(), R, nil, nil)
	plan, _ := BuildPlan(ls, rs, State{}, opt)
	nErr, nCanc := 0, 0
	Execute(context.Background(), plan, L, R, State{}, opt, nil, func(i int, x Result) {
		switch {
		case x.Err == "annulé":
			nCanc++
		case x.Err != "":
			nErr++
		}
	})
	if halts != 1 || nErr < 5 || nErr > 10 || nCanc < 45 {
		t.Fatalf("arrêt attendu : halts=%d erreurs=%d annulées=%d", halts, nErr, nCanc)
	}
}
