package syncer

import (
	"context"
	"testing"

	"synkro/internal/vfs"
)

// runHash : comme run, avec la comparaison des empreintes après l'analyse.
func runHash(t *testing.T, l, r vfs.FS, st State, opt Options) (State, *Plan) {
	t.Helper()
	ls, _ := Scan(context.Background(), l, nil, nil)
	rs, _ := Scan(context.Background(), r, nil, nil)
	plan, err := BuildPlan(ls, rs, st, opt)
	if err != nil {
		t.Fatal(err)
	}
	CompareHashes(context.Background(), plan, l, r, st, opt)
	ns, res := Execute(context.Background(), plan, l, r, st, opt, nil, nil)
	for _, x := range res {
		if x.Err != "" {
			t.Errorf("action %s %s : %s", x.Kind, x.Path, x.Err)
		}
	}
	return ns, plan
}

func TestHashMirror(t *testing.T) {
	a, b, la, lb := locals(t)
	write(t, a, "f.txt", "AAAA", t0)
	write(t, b, "f.txt", "BBBB", t0) // même taille, même date, contenu différent
	write(t, a, "g.txt", "same", t0)
	write(t, b, "g.txt", "same", t0)
	_, plan := run(t, la, lb, nil, Options{Mode: Mirror, KeepDates: true})
	if len(plan.Actions) != 0 || read(t, b, "f.txt") != "BBBB" {
		t.Fatalf("sans empreinte, rien ne doit être vu : %+v", plan.Actions)
	}
	st, plan := runHash(t, la, lb, nil, Options{Mode: Mirror, CompareHash: true, KeepDates: true})
	if len(plan.Actions) != 1 || plan.Actions[0].Kind != CopyLR || read(t, b, "f.txt") != "AAAA" {
		t.Fatalf("empreinte : %+v / %q", plan.Actions, read(t, b, "f.txt"))
	}
	if st["f.txt"].H == "" || st["g.txt"].H == "" {
		t.Fatalf("empreintes non mémorisées : %+v", st)
	}
}

func TestHashTwoWay(t *testing.T) {
	a, b, la, lb := locals(t)
	write(t, a, "f.txt", "AAAA", t0)
	write(t, b, "f.txt", "AAAA", t0)
	opt := Options{Mode: TwoWay, CompareHash: true}
	st, _ := runHash(t, la, lb, nil, opt)
	write(t, b, "f.txt", "CCCC", t0) // modifié à droite, date remise à l'identique
	st, plan := runHash(t, la, lb, st, opt)
	if len(plan.Actions) != 1 || plan.Actions[0].Kind != CopyRL || read(t, a, "f.txt") != "CCCC" {
		t.Fatalf("bidirectionnel : %+v", plan.Actions)
	}
	// modifié des deux côtés : conflit
	write(t, a, "f.txt", "DDDD", t0)
	write(t, b, "f.txt", "EEEE", t0)
	ls, _ := Scan(context.Background(), la, nil, nil)
	rs, _ := Scan(context.Background(), lb, nil, nil)
	p2, _ := BuildPlan(ls, rs, st, opt)
	CompareHashes(context.Background(), p2, la, lb, st, opt)
	if p2.Conflicts != 1 || !p2.Actions[0].Conflict {
		t.Fatalf("conflit attendu : %+v", p2.Actions)
	}
}

func TestRestore(t *testing.T) {
	a, b, la, lb := locals(t)
	write(t, a, "keep.txt", "local", t0) // seulement à gauche : gardé
	write(t, a, "f.txt", "abîmé", t0.Add(3600e9))
	write(t, b, "f.txt", "bon", t0)
	write(t, b, "sub/x.txt", "x", t0)
	_, plan := run(t, la, lb, nil, Options{Mode: Restore, KeepDates: true})
	if read(t, a, "f.txt") != "bon" || read(t, a, "sub/x.txt") != "x" || read(t, a, "keep.txt") != "local" {
		t.Fatalf("restauration : %+v", plan.Actions)
	}
	for _, x := range plan.Actions {
		if x.Kind == DelL || x.Kind == DelR || x.Kind == CopyLR {
			t.Fatalf("action interdite en restauration : %+v", x)
		}
	}
	if exists(b, "keep.txt") {
		t.Fatal("la sauvegarde ne doit pas être modifiée")
	}
}
