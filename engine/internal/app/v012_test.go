package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"synkro/internal/syncer"
	"synkro/internal/vfs"
)

func TestRotationBySizeAndKeep(t *testing.T) {
	dir := t.TempDir()
	applyRotation(map[string]string{"logMaxMB": "1", "logDays": "0", "logKeep": "2"})
	defer applyRotation(map[string]string{})
	rf, err := OpenRotating(filepath.Join(dir, "synkrod.log"))
	if err != nil {
		t.Fatal(err)
	}
	line := []byte(time.Now().Format("2006/01/02 15:04:05") + " " + strings.Repeat("x", 1000) + "\n")
	for i := 0; i < 4500; i++ { // ~4,5 Mo → 4 rotations, 2 gardées
		rf.Write(line)
	}
	old := rotated(filepath.Join(dir, "synkrod"))
	if len(old) != 2 {
		t.Fatalf("anciens fichiers gardés : %d (%v)", len(old), old)
	}
	st, _ := os.Stat(filepath.Join(dir, "synkrod.log"))
	if st.Size() > 1<<20 {
		t.Fatalf("journal courant trop gros : %d", st.Size())
	}
}

func TestRotationByDate(t *testing.T) {
	dir := t.TempDir()
	applyRotation(map[string]string{"logMaxMB": "100", "logDays": "1", "logKeep": "5"})
	defer applyRotation(map[string]string{})
	p := filepath.Join(dir, "abc.log")
	old := time.Now().AddDate(0, 0, -2).Format("2006-01-02 15:04:05")
	os.WriteFile(p, []byte(old+"  ancienne ligne\n"), 0o600)
	appendRotating(p, []byte(time.Now().Format("2006-01-02 15:04:05")+"  nouvelle\n"))
	if r := rotated(filepath.Join(dir, "abc")); len(r) != 1 {
		t.Fatalf("pas de rotation par date : %v", r)
	}
	b, _ := os.ReadFile(p)
	if strings.Contains(string(b), "ancienne") {
		t.Fatal("ancienne ligne restée dans le journal courant")
	}
}

func TestMigrateOldLog(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "logs"), 0o700)
	os.WriteFile(filepath.Join(dir, "logs", "synkrod.log.1"), []byte("2026/11/20 17:05:21 === Synkro\n"), 0o600)
	MigrateOldLogs(dir)
	if _, err := os.Stat(filepath.Join(dir, "logs", "synkrod.2026-11-20_170521.log")); err != nil {
		t.Fatal("synkrod.log.1 non renommé avec sa date")
	}
}

func TestJobLogOffAndDetail(t *testing.T) {
	store, _ := OpenStore(t.TempDir())
	a, b := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(a, "f.txt"), []byte("bonjour"), 0o644)
	j, err := store.Save(Job{Name: "off", Left: Endpoint{Type: "local", Path: a}, Right: Endpoint{Type: "local", Path: b}, Options: syncer.Options{Mode: syncer.Mirror}, Log: "off"})
	if err != nil {
		t.Fatal(err)
	}
	store.AppendLog(j.ID, "ligne")
	if store.ReadLog(j.ID, 1<<20) != "" {
		t.Fatal("journal écrit alors qu'il est désactivé")
	}
	j.Log = "detail"
	store.Save(j)
	r := NewRunner(store)
	r.RunBlocking(j.ID, true, nil)
	lg := store.ReadLog(j.ID, 1<<20)
	if !strings.Contains(lg, "transfert f.txt") || !strings.Contains(lg, "(gauche : 7 o") {
		t.Fatalf("journal détaillé incomplet :\n%s", lg)
	}
	j.Log = "bizarre"
	j, _ = store.Save(j)
	if j.Log != "" {
		t.Fatalf("valeur inconnue gardée : %q", j.Log)
	}
}

func TestExportImport(t *testing.T) {
	src, _ := OpenStore(t.TempDir())
	a := t.TempDir()
	sftpEP := Endpoint{Type: "sftp", SFTP: &vfs.SFTPConfig{Host: "nas", Port: 22, User: "moi", Password: "secret", Path: "/x"}}
	j1, err := src.Save(Job{Name: "Photos", Left: Endpoint{Type: "local", Path: a}, Right: sftpEP, Options: syncer.Options{Mode: syncer.Backup}, Log: "detail"})
	if err != nil {
		t.Fatal(err)
	}
	src.EditGroup("create", "Soir", "")
	src.JobGroup(j1.ID, "add", "Soir")
	if _, err := src.AddSchedule(Schedule{Kind: "job", Ref: j1.ID, At: time.Now().Add(time.Hour), Repeat: "daily"}); err != nil {
		t.Fatal(err)
	}
	src.SetSettings(map[string]string{"theme": "dark", "sideWidth": "300"})

	for _, pw := range []bool{false, true} {
		cf, err := src.Export(nil, pw)
		if err != nil {
			t.Fatal(err)
		}
		p, err := WriteExport(t.TempDir(), cf)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := os.ReadFile(p)
		if strings.Contains(string(raw), "secret") != pw {
			t.Fatalf("mot de passe dans le fichier : %v, voulu %v", !pw, pw)
		}
		if strings.Contains(string(raw), "sideWidth") {
			t.Fatal("réglage d'affichage exporté")
		}
		cf2, err := ParseConfig(raw)
		if err != nil {
			t.Fatal(err)
		}
		dst, _ := OpenStore(t.TempDir())
		res, err := dst.Import(cf2, ImportOptions{Settings: true})
		if err != nil || len(res.Added) != 1 || res.Schedules != 1 || res.Groups != 1 || !res.Settings {
			t.Fatalf("import : %+v %v", res, err)
		}
		if (len(res.NeedPassword) == 1) == pw {
			t.Fatalf("mot de passe à saisir mal signalé : %+v", res)
		}
		got, _ := dst.Get(dst.List()[0].ID)
		if got.Log != "detail" || len(got.Groups) != 1 || got.Groups[0] != "Soir" || dst.Settings()["theme"] != "dark" {
			t.Fatalf("tâche importée : %+v", got)
		}
		if pw && got.Right.SFTP.Password != "secret" {
			t.Fatalf("mot de passe importé : %q", got.Right.SFTP.Password)
		}
		// deuxième import : renommée, puis remplacée en gardant le mot de passe
		res, _ = dst.Import(cf2, ImportOptions{})
		if len(res.Renamed) != 1 || len(dst.List()) != 2 {
			t.Fatalf("doublon : %+v", res)
		}
		res, _ = dst.Import(cf2, ImportOptions{Replace: true})
		if len(res.Replaced) != 1 || len(dst.List()) != 2 {
			t.Fatalf("remplacement : %+v", res)
		}
		if pw {
			g2, _ := dst.Get(dst.List()[0].ID)
			if g2.Right.SFTP.Password != "secret" {
				t.Fatal("mot de passe perdu au remplacement")
			}
		}
	}
	// une seule tâche
	cf, _ := src.Export([]string{j1.ID}, false)
	if cf.All || len(cf.Jobs) != 1 || cf.Settings != nil || !strings.Contains(ExportFileName(cf), "Photos") {
		t.Fatalf("export d'une tâche : %+v", cf)
	}
	if _, err := ParseConfig([]byte(`{"a":1}`)); err == nil {
		t.Fatal("fichier étranger accepté")
	}
}

func TestProgressLine(t *testing.T) {
	st := Status{State: "syncing", Progress: syncer.Progress{DoneActions: 3, TotalActions: 10, DoneBytes: 1 << 30, TotalBytes: 4 << 30, ElapsedMs: 100000, Current: "a/b.pst"}}
	m := progressLine(st, 2*time.Minute)
	for _, w := range []string{"3 action(s) sur 10", "1,0 Go sur 4,0 Go (25 %)", "reste environ", "a/b.pst"} {
		if !strings.Contains(m, w) {
			t.Fatalf("%q absent de %q", w, m)
		}
	}
}

func TestExportEncrypted(t *testing.T) {
	src, _ := OpenStore(t.TempDir())
	ep := Endpoint{Type: "sftp", SFTP: &vfs.SFTPConfig{Host: "nas", Port: 22, User: "moi", Password: "secret", Path: "/x"}}
	src.Save(Job{Name: "Photos", Left: Endpoint{Type: "local", Path: t.TempDir()}, Right: ep, Options: syncer.Options{Mode: syncer.Backup}})
	cf, _ := src.Export(nil, true)
	if err := cf.Seal("abc"); err == nil {
		t.Fatal("mot de passe trop court accepté")
	}
	if err := cf.Seal("s3cret-fichier"); err != nil {
		t.Fatal(err)
	}
	p, _ := WriteExport(t.TempDir(), cf)
	raw, _ := os.ReadFile(p)
	if strings.Contains(string(raw), "secret\"") || strings.Contains(string(raw), "Photos") || strings.Contains(string(raw), "nas") {
		t.Fatal("contenu en clair dans le fichier chiffré")
	}
	cf2, _ := ParseConfig(raw)
	if err := cf2.Open("mauvais"); err != ErrBadPassword {
		t.Fatalf("mauvais mot de passe : %v", err)
	}
	if err := cf2.Open("s3cret-fichier"); err != nil || len(cf2.Jobs) != 1 || cf2.Jobs[0].Right.SFTP.Password != "secret" {
		t.Fatalf("ouverture : %v %+v", err, cf2.Jobs)
	}
}
