package syncer

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"synkro/internal/vfs"
)

// lockedFS : les n premières ouvertures de « bloque.pst » échouent (fichier verrouillé).
type lockedFS struct {
	*vfs.Local
	n int
}

func (f *lockedFS) Open(p string) (io.ReadCloser, error) {
	if filepath.Base(p) == "bloque.pst" && f.n > 0 {
		f.n--
		return nil, vfs.ErrLockedTest
	}
	return f.Local.Open(p)
}

func runLocked(t *testing.T, fails int, answers []LockChoice) (map[string]string, []int, bool) {
	l, r := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(l, "bloque.pst"), []byte("outlook"), 0o644)
	os.WriteFile(filepath.Join(l, "libre.txt"), []byte("ok"), 0o644)
	L0, _ := vfs.NewLocal(l)
	L := &lockedFS{L0, fails}
	R, _ := vfs.NewLocal(r)
	var attempts []int
	opt := Options{Mode: Mirror, Parallel: 1}
	opt.OnLocked = func(p string, err error, attempt int) LockChoice {
		attempts = append(attempts, attempt)
		a := answers[0]
		answers = answers[1:]
		return a
	}
	ls, _ := Scan(context.Background(), L, nil, nil)
	rs, _ := Scan(context.Background(), R, nil, nil)
	plan, _ := BuildPlan(ls, rs, State{}, opt)
	res := map[string]string{}
	Execute(context.Background(), plan, L, R, State{}, opt, nil, func(i int, x Result) { res[x.Path] = x.Err })
	_, err := os.Stat(filepath.Join(r, "bloque.pst"))
	return res, attempts, err == nil
}

func TestLockedRetryThenOK(t *testing.T) {
	res, att, copied := runLocked(t, 2, []LockChoice{LockRetry, LockRetry})
	if !copied || res["bloque.pst"] != "" || len(att) != 2 || att[1] != 2 {
		t.Fatalf("recommencer : %v %v copié=%v", res, att, copied)
	}
}

func TestLockedIgnore(t *testing.T) {
	res, att, copied := runLocked(t, 5, []LockChoice{LockIgnore})
	if copied || res["bloque.pst"] == "" || res["libre.txt"] != "" || len(att) != 1 {
		t.Fatalf("ignorer : %v %v copié=%v", res, att, copied)
	}
}
