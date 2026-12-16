package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"synkro/internal/syncer"
)

// mise à jour automatique : l'installateur reçoit /UPDATE et le dossier de Synkro (en dernier)
func TestInstallerArgs(t *testing.T) {
	a, err := installerArgs("en")
	if err != nil {
		t.Fatal(err)
	}
	exe, _ := os.Executable()
	exe, _ = filepath.EvalSymlinks(exe)
	if !strings.HasPrefix(a, "/UPDATE") || !strings.Contains(a, " /EN ") || !strings.HasSuffix(a, " /D="+filepath.Dir(exe)) {
		t.Fatalf("paramètres : %q", a)
	}
}

// tâche désactivée : jamais lancée (à la main, en série), gardée après « Modifier »
func TestDisabledJob(t *testing.T) {
	store, _ := OpenStore(t.TempDir())
	j, _ := store.Save(Job{Name: "D", Left: Endpoint{Type: "local", Path: t.TempDir()}, Right: Endpoint{Type: "local", Path: t.TempDir()}, Options: syncer.Options{Mode: syncer.Mirror}})
	if err := store.SetDisabled(j.ID, true); err != nil {
		t.Fatal(err)
	}
	j2, _ := store.Get(j.ID)
	store.Save(j2) // formulaire « Modifier » : l'état ne change pas
	if x, _ := store.Get(j.ID); !x.Disabled {
		t.Fatal("désactivation perdue après enregistrement")
	}
	r := NewRunner(store)
	if err := r.Start(j.ID, false); err != errDisabled {
		t.Fatalf("lancement d'une tâche désactivée : %v", err)
	}
	if err := r.Queue([]string{j.ID}); err == nil {
		t.Fatal("série de tâches désactivées acceptée")
	}
	store.SetDisabled(j.ID, false)
	if err := r.Start(j.ID, false); err != nil {
		t.Fatal(err)
	}
	r.WaitIdle(5 * time.Second)
}

// settings.json créé par l'installateur (langue seule) : premier lancement quand même, langue gardée
func TestInstallerSettings(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "settings.json"), []byte("{\r\n  \"lang\": \"en\"\r\n}\r\n"), 0o600)
	s, err := OpenStore(d)
	if err != nil {
		t.Fatal(err)
	}
	if !s.FirstRun || s.Setting("lang", "") != "en" {
		t.Fatalf("premier lancement %v, réglages %v", s.FirstRun, s.Settings())
	}
	s2, _ := OpenStore(d)
	if s2.FirstRun {
		t.Fatal("2e lancement vu comme le premier")
	}
}
