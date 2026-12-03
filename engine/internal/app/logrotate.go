package app

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Rotation des journaux (synkrod.log et journaux des tâches) : quand un fichier
// dépasse la taille maximale, ou couvre plus de N jours, il est renommé avec
// sa date de début (« synkrod.2026-12-03_090000.log ») et un nouveau commence.
// Seuls les plus récents des anciens fichiers sont gardés.
type rotCfg struct {
	max  int64 // octets (0 = pas de limite de taille)
	days int   // jours (0 = pas de changement selon la date)
	keep int   // anciens fichiers gardés par journal
}

// réglages par défaut : 10 Mo, 7 jours, 5 anciens fichiers
const (
	defLogMaxMB = 10
	defLogDays  = 7
	defLogKeep  = 5
)

var rotation atomic.Pointer[rotCfg]

func init() { rotation.Store(&rotCfg{defLogMaxMB << 20, defLogDays, defLogKeep}) }

func applyRotation(m map[string]string) {
	num := func(k string, def, lo, hi int) int {
		if n, err := strconv.Atoi(m[k]); err == nil && n >= lo && n <= hi {
			return n
		}
		return def
	}
	rotation.Store(&rotCfg{
		max:  int64(num("logMaxMB", defLogMaxMB, 1, 1000)) << 20,
		days: num("logDays", defLogDays, 0, 365),
		keep: num("logKeep", defLogKeep, 1, 100),
	})
}

var logStartRe = regexp.MustCompile(`^(\d{4})[/-](\d{2})[/-](\d{2})[ T](\d{2}):(\d{2}):(\d{2})`)

// fileStart : date de la première ligne du journal (zéro si inconnue).
func fileStart(path string) time.Time {
	f, err := os.Open(path)
	if err != nil {
		return time.Time{}
	}
	defer f.Close()
	b := make([]byte, 32)
	n, _ := f.Read(b)
	b = bytes.TrimPrefix(b[:n], []byte("\xef\xbb\xbf"))
	m := logStartRe.FindSubmatch(b)
	if m == nil {
		if st, err := f.Stat(); err == nil {
			return st.ModTime()
		}
		return time.Time{}
	}
	t, err := time.ParseInLocation("2006-01-02 15:04:05", fmt.Sprintf("%s-%s-%s %s:%s:%s", m[1], m[2], m[3], m[4], m[5], m[6]), time.Local)
	if err != nil {
		return time.Time{}
	}
	return t
}

func needRotate(size int64, start time.Time, add int, c *rotCfg) bool {
	if size == 0 {
		return false
	}
	if c.max > 0 && size+int64(add) > c.max {
		return true
	}
	if c.days > 0 && !start.IsZero() {
		// au changement de jour : une rotation tous les N jours commence à minuit
		y, m, d := start.Date()
		limit := time.Date(y, m, d, 0, 0, 0, 0, time.Local).AddDate(0, 0, c.days)
		return !time.Now().Before(limit)
	}
	return false
}

// rotateNow renomme le journal avec sa date de début, puis ne garde que les
// plus récents des anciens fichiers.
func rotateNow(path string, start time.Time, keep int) {
	base := strings.TrimSuffix(path, ".log")
	if start.IsZero() {
		start = time.Now()
		if st, err := os.Stat(path); err == nil {
			start = st.ModTime()
		}
	}
	name := base + "." + start.Format("2006-01-02_150405") + ".log"
	for i := 2; ; i++ {
		if _, err := os.Stat(name); err != nil {
			break
		}
		name = fmt.Sprintf("%s.%s-%d.log", base, start.Format("2006-01-02_150405"), i)
	}
	if os.Rename(path, name) == nil {
		pruneRotated(base, keep)
	}
}

// rotated : anciens fichiers d'un journal, du plus ancien au plus récent.
func rotated(base string) []string {
	files, _ := filepath.Glob(base + ".[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]_*.log")
	sort.Strings(files)
	return files
}

func pruneRotated(base string, keep int) {
	files := rotated(base)
	for i := 0; i < len(files)-keep; i++ {
		os.Remove(files[i])
	}
}

// RotatingFile : journal du moteur (synkrod.log) qui change de fichier selon
// la taille ou la date, sans redémarrer Synkro.
type RotatingFile struct {
	mu    sync.Mutex
	path  string
	f     *os.File
	size  int64
	start time.Time
}

func OpenRotating(path string) (*RotatingFile, error) {
	r := &RotatingFile{path: path}
	return r, r.open()
}

func (r *RotatingFile) open() error {
	f, err := os.OpenFile(r.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	r.f, r.size, r.start = f, 0, time.Time{}
	if st, err := f.Stat(); err == nil && st.Size() > 0 {
		r.size, r.start = st.Size(), fileStart(r.path)
	}
	return nil
}

func (r *RotatingFile) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if c := rotation.Load(); needRotate(r.size, r.start, len(p), c) {
		r.f.Close()
		rotateNow(r.path, r.start, c.keep)
		if err := r.open(); err != nil {
			return 0, err
		}
	}
	if r.size == 0 {
		r.start = time.Now()
	}
	n, err := r.f.Write(p)
	r.size += int64(n)
	return n, err
}

// MigrateOldLogs : l'ancien « synkrod.log.1 » (versions 0.1.0 et 0.1.1) prend le
// nom daté des anciens journaux, pour être compté et supprimé comme eux.
func MigrateOldLogs(dataDir string) {
	old, _ := filepath.Glob(filepath.Join(dataDir, "logs", "*.log.1"))
	for _, f := range old {
		base := strings.TrimSuffix(strings.TrimSuffix(f, ".1"), ".log")
		start := fileStart(f)
		if start.IsZero() {
			if st, err := os.Stat(f); err == nil {
				start = st.ModTime()
			}
		}
		name := base + "." + start.Format("2006-01-02_150405") + ".log"
		for i := 2; ; i++ { // jamais écraser un ancien journal
			if _, err := os.Stat(name); err != nil {
				break
			}
			name = fmt.Sprintf("%s.%s-%d.log", base, start.Format("2006-01-02_150405"), i)
		}
		os.Rename(f, name)
	}
	c := rotation.Load()
	for _, f := range old {
		pruneRotated(strings.TrimSuffix(strings.TrimSuffix(f, ".1"), ".log"), c.keep)
	}
}

// journaux des tâches : un verrou pour l'écriture et la rotation, et la date de
// début de chaque fichier gardée en mémoire
var (
	jobLogMu    sync.Mutex
	jobLogStart = map[string]time.Time{}
)

func appendRotating(path string, data []byte) {
	jobLogMu.Lock()
	defer jobLogMu.Unlock()
	start, known := jobLogStart[path]
	if st, err := os.Stat(path); err == nil && st.Size() > 0 {
		if !known {
			start = fileStart(path)
		}
		if c := rotation.Load(); needRotate(st.Size(), start, len(data), c) {
			rotateNow(path, start, c.keep)
			start = time.Time{}
		}
	} else {
		start = time.Time{}
	}
	if start.IsZero() {
		start = time.Now()
	}
	jobLogStart[path] = start
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	f.Write(data)
	f.Close()
}
