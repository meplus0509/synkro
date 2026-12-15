package syncer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"sync"
	"sync/atomic"

	"synkro/internal/vfs"
)

// ctxReader interrompt la lecture dès que la tâche est annulée.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
	n   *atomic.Int64
}

func (c ctxReader) Read(b []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := c.r.Read(b)
	c.n.Add(int64(n))
	return n, err
}

// hashFile renvoie l'empreinte SHA-256 (32 premiers caractères hexadécimaux) d'un fichier.
func hashFile(ctx context.Context, fs vfs.FS, p string, read *atomic.Int64) (string, error) {
	f, err := fs.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	buf := make([]byte, 256<<10)
	if _, err := io.CopyBuffer(h, ctxReader{ctx, f, read}, buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil))[:32], nil
}

// hashWhy : raison affichée pour un fichier de même taille et de même date mais
// de contenu différent.
const hashWhy = "contenu différent (même taille, même date)"

// CompareHashes (option CompareHash) relit les fichiers jugés identiques (même
// taille, même date) des deux côtés et compare leur empreinte. Un contenu
// différent devient une copie :
//   - miroir, sauvegarde : gauche → droite ;
//   - restauration : droite → gauche ;
//   - bidirectionnel : vers le côté dont l'empreinte n'a pas changé depuis la
//     dernière synchro ; sinon c'est un conflit (choix comme pour les autres).
//
// Les fichiers illisibles restent « identiques » et sont listés dans plan.HashFailed.
func CompareHashes(ctx context.Context, plan *Plan, left, right vfs.FS, prev State, opt Options) {
	var idx []int
	var total int64
	for i, a := range plan.Same {
		if a.Kind == Same && !a.IsDir {
			idx = append(idx, i)
			total += a.Size
		}
	}
	if len(idx) == 0 {
		return
	}
	if plan.hashes == nil {
		plan.hashes = make(map[string][2]string, len(idx))
	}
	workers := 4
	if opt.Parallel > 0 && opt.Parallel < workers {
		workers = opt.Parallel
	}
	type res struct {
		i      int
		hl, hr string
		err    error
	}
	jobs, out := make(chan int), make(chan res)
	var read atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				p := plan.Same[i].Path
				var hr string
				var er error
				var w2 sync.WaitGroup
				w2.Add(1)
				go func() { defer w2.Done(); hr, er = hashFile(ctx, right, p, &read) }()
				hl, el := hashFile(ctx, left, p, &read)
				w2.Wait()
				if el == nil {
					el = er
				}
				out <- res{i, hl, hr, el}
			}
		}()
	}
	go func() {
		defer close(jobs)
		for _, i := range idx {
			select {
			case jobs <- i:
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() { wg.Wait(); close(out) }()

	diff := map[int]res{}
	done := 0
	for r := range out {
		done++
		p := plan.Same[r.i].Path
		switch {
		case r.err != nil:
			if ctx.Err() == nil {
				plan.HashFailed = append(plan.HashFailed, p+" : "+r.err.Error())
			}
		case r.hl == r.hr:
			plan.hashes[p] = [2]string{r.hl, r.hr}
		default:
			diff[r.i] = r
		}
		if opt.OnHash != nil {
			opt.OnHash(done, len(idx), read.Load())
		}
	}
	if ctx.Err() != nil || len(diff) == 0 {
		return
	}

	keep := make([]Action, 0, len(plan.Same)-len(diff))
	var acts []Action
	for i, a := range plan.Same {
		r, ok := diff[i]
		if !ok {
			keep = append(keep, a)
			continue
		}
		plan.Unchanged--
		plan.hashes[a.Path] = [2]string{r.hl, r.hr}
		l, rr := plan.Left[a.Path], plan.Right[a.Path]
		n := Action{Path: a.Path, Left: a.Left, Right: a.Right}
		switch opt.Mode {
		case Restore:
			n.Kind, n.Size, n.Reason = CopyRL, rr.Size, hashWhy
		case TwoWay:
			s, inS := prev[a.Path]
			known := inS && s.H != ""
			switch {
			case known && r.hr == s.H:
				n.Kind, n.Size, n.Reason = CopyLR, l.Size, "modifié à gauche : "+hashWhy
			case known && r.hl == s.H:
				n.Kind, n.Size, n.Reason = CopyRL, rr.Size, "modifié à droite : "+hashWhy
			default:
				n.Kind, n.Size, n.Conflict = CopyLR, l.Size, true
				n.Reason = "conflit : " + hashWhy
				if n.Left == nil {
					n.Left, n.Right = sideOf(l, true), sideOf(rr, true)
				}
				plan.Conflicts++
			}
		default:
			n.Kind, n.Size, n.Reason = CopyLR, l.Size, hashWhy
		}
		plan.TotalBytes += n.Size
		acts = append(acts, n)
	}
	plan.Same = keep
	// après les créations de dossiers, avant les suppressions de dossiers
	at := 0
	for at < len(plan.Actions) && (plan.Actions[at].Kind == MkdirL || plan.Actions[at].Kind == MkdirR) {
		at++
	}
	plan.Actions = append(plan.Actions[:at], append(acts, plan.Actions[at:]...)...)
}
