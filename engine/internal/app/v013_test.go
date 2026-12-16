package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"synkro/internal/syncer"
)

func TestCreateRight(t *testing.T) {
	d := filepath.Join(t.TempDir(), "a", "b")
	made, err := createRight(Endpoint{Type: "local", Path: d})
	if err != nil || made != d {
		t.Fatalf("création : %q %v", made, err)
	}
	if st, err := os.Stat(d); err != nil || !st.IsDir() {
		t.Fatal("dossier absent")
	}
	if made, err := createRight(Endpoint{Type: "local", Path: d}); err != nil || made != "" {
		t.Fatalf("existant : %q %v", made, err)
	}
	for _, n := range []string{"", "..", "a/b", "x:y", "fin."} {
		if validDirName(n) == nil {
			t.Errorf("nom %q accepté", n)
		}
	}
	if validDirName("Sauvegarde 2026") != nil {
		t.Error("nom correct refusé")
	}
}

func TestStayAwakeCounter(t *testing.T) {
	var calls []bool
	old := awakeSet
	awakeSet = func(on bool) { calls = append(calls, on) }
	defer func() { awakeSet = old }()
	r1 := stayAwake()
	r2 := stayAwake()
	r1()
	r1()
	r2()
	if len(calls) != 2 || !calls[0] || calls[1] {
		t.Fatalf("appels : %v", calls)
	}
}

// Restauration : dossier de gauche disparu → recréé puis rempli ; sauvegarde
// absente → message clair.
func TestRestoreRecreatesLeft(t *testing.T) {
	base := t.TempDir()
	l, rdir := filepath.Join(base, "orig"), filepath.Join(base, "bak")
	put(t, rdir, "a/x.txt", "x", time.Now().Add(-time.Hour))
	store, _ := OpenStore(t.TempDir())
	j, _ := store.Save(Job{Name: "R", Left: Endpoint{Type: "local", Path: l}, Right: Endpoint{Type: "local", Path: rdir}, Options: syncer.Options{Mode: syncer.Mirror}})
	r := NewRunner(store)
	wait := func() {
		time.Sleep(50 * time.Millisecond)
		for i := 0; i < 500 && r.Busy(j.ID); i++ {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if err := r.StartRestore(j.ID, false, nil, nil); err != nil {
		t.Fatal(err)
	}
	wait()
	if b, err := os.ReadFile(filepath.Join(l, "a", "x.txt")); err != nil || string(b) != "x" {
		t.Fatalf("restauration : %v (%s)", err, r.Status(j.ID).Message)
	}
	os.RemoveAll(rdir)
	if err := r.StartRestore(j.ID, false, nil, nil); err != nil {
		t.Fatal(err)
	}
	wait()
	if st := r.Status(j.ID); st.State != "error" || !strings.Contains(st.Message, "sauvegarde introuvable") {
		t.Fatalf("sauvegarde absente : %s %q", st.State, st.Message)
	}
}

// Restauration en deux temps : analyse (liste), puis restauration sans les
// éléments écartés ; la sauvegarde n'est jamais modifiée.
func TestRestorePreview(t *testing.T) {
	l, rdir := t.TempDir(), t.TempDir()
	old := time.Now().Add(-time.Hour)
	put(t, rdir, "a.txt", "a", old)
	put(t, rdir, "b.txt", "b", old)
	put(t, l, "c.txt", "c", old)
	store, _ := OpenStore(t.TempDir())
	j, _ := store.Save(Job{Name: "P", Left: Endpoint{Type: "local", Path: l}, Right: Endpoint{Type: "local", Path: rdir}, Options: syncer.Options{Mode: syncer.Mirror}})
	r := NewRunner(store)
	wait := func() {
		time.Sleep(50 * time.Millisecond)
		for i := 0; i < 500 && r.Busy(j.ID); i++ {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if err := r.StartRestore(j.ID, true, nil, nil); err != nil {
		t.Fatal(err)
	}
	wait()
	if st := r.Status(j.ID); st.Restore != "preview" || st.State != "done" {
		t.Fatalf("analyse : %+v", st)
	}
	if _, err := os.Stat(filepath.Join(l, "a.txt")); err == nil {
		t.Fatal("l'analyse ne doit rien copier")
	}
	// "right" doit être ignoré (la sauvegarde ne bouge pas), "none" respecté
	if err := r.StartRestore(j.ID, false, map[string]string{"b.txt": "none", "c.txt": "right"}, nil); err != nil {
		t.Fatal(err)
	}
	wait()
	if _, err := os.Stat(filepath.Join(l, "a.txt")); err != nil {
		t.Fatalf("a.txt non restauré : %s", r.Status(j.ID).Message)
	}
	if _, err := os.Stat(filepath.Join(l, "b.txt")); err == nil {
		t.Fatal("b.txt écarté mais restauré")
	}
	if _, err := os.Stat(filepath.Join(rdir, "c.txt")); err == nil {
		t.Fatal("la sauvegarde a été modifiée")
	}
	if _, err := os.Stat(filepath.Join(l, "c.txt")); err != nil {
		t.Fatal("c.txt supprimé à gauche")
	}
}

// Miroir avec une source vide : arrêt par le garde-fou, signalé à l'interface.
func TestEmptySourceFlag(t *testing.T) {
	l, rdir := t.TempDir(), t.TempDir()
	put(t, rdir, "a.txt", "a", time.Now())
	store, _ := OpenStore(t.TempDir())
	j, _ := store.Save(Job{Name: "E", Left: Endpoint{Type: "local", Path: l}, Right: Endpoint{Type: "local", Path: rdir}, Options: syncer.Options{Mode: syncer.Mirror}})
	r := NewRunner(store)
	if err := r.Start(j.ID, true); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	for i := 0; i < 500 && r.Busy(j.ID); i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if st := r.Status(j.ID); st.State != "error" || !st.EmptySource {
		t.Fatalf("statut : %s %v %q", st.State, st.EmptySource, st.Message)
	}
}

// Dossier de gauche disparu, sauvegarde présente : restauration proposée.
func TestLeftMissingFlag(t *testing.T) {
	base, rdir := t.TempDir(), t.TempDir()
	put(t, rdir, "a.txt", "a", time.Now())
	store, _ := OpenStore(t.TempDir())
	j, _ := store.Save(Job{Name: "M", Left: Endpoint{Type: "local", Path: base + "/absent"}, Right: Endpoint{Type: "local", Path: rdir}, Options: syncer.Options{Mode: syncer.Mirror}})
	r := NewRunner(store)
	if err := r.Start(j.ID, true); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	for i := 0; i < 500 && r.Busy(j.ID); i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if st := r.Status(j.ID); st.State != "error" || !st.EmptySource || !st.LeftMissing {
		t.Fatalf("statut : %s %v %v %q", st.State, st.EmptySource, st.LeftMissing, st.Message)
	}
}

// Accès disque qui ne répond pas : le passage rend la main.
func TestDiskStepTimeout(t *testing.T) {
	old := diskStepTimeout
	diskStepTimeout = 50 * time.Millisecond
	defer func() { diskStepTimeout = old }()
	if err := diskStep(context.Background(), func() { time.Sleep(time.Second) }); err == nil {
		t.Fatal("délai dépassé attendu")
	}
	if err := diskStep(context.Background(), func() {}); err != nil {
		t.Fatal(err)
	}
}

// Effacer : le résultat affiché disparaît, la tâche redevient « prête ».
func TestClear(t *testing.T) {
	l, rdir := t.TempDir(), t.TempDir()
	put(t, l, "a.txt", "a", time.Now())
	store, _ := OpenStore(t.TempDir())
	j, _ := store.Save(Job{Name: "C", Left: Endpoint{Type: "local", Path: l}, Right: Endpoint{Type: "local", Path: rdir}, Options: syncer.Options{Mode: syncer.Mirror}})
	r := NewRunner(store)
	r.Start(j.ID, false)
	time.Sleep(50 * time.Millisecond)
	for i := 0; i < 500 && r.Busy(j.ID); i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if p, _ := r.Details(j.ID); len(p) == 0 {
		t.Fatal("analyse vide")
	}
	store.update(j.ID, func(x *Job) { x.LastResult = "OK" })
	if err := r.Clear(j.ID); err != nil {
		t.Fatal(err)
	}
	if !r.Status(j.ID).Cleared {
		t.Fatal("après Effacer : Status.Cleared attendu (pastille blanche)")
	}
	if x, _ := store.Get(j.ID); x.LastResult != "OK" {
		t.Fatalf("après Effacer : dernier résultat perdu (%q)", x.LastResult)
	}
	if p, _ := r.Details(j.ID); len(p) != 0 || r.Status(j.ID).State != "idle" {
		t.Fatalf("après Effacer : %d action(s), %s", len(p), r.Status(j.ID).State)
	}
}
