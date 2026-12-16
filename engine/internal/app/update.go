package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Mises à jour : dernière Release publiée sur GitHub (les brouillons ne sont pas vus).

// UpdateRepo : dépôt GitHub des versions publiées.
const UpdateRepo = "meplus0509/synkro"

// UpdatePage : page de téléchargement affichée dans « À propos ».
const UpdatePage = "https://github.com/" + UpdateRepo + "/releases/latest"

// RunInstaller lance l'installateur téléchargé avec ses paramètres puis ferme
// Synkro (Windows, fenêtre).
var RunInstaller func(path, args string) error

// installerArgs : mise à jour automatique dans le dossier de Synkro (/UPDATE :
// sans questions, l'installateur attend la fermeture de Synkro puis le rouvre).
// /D= doit être le dernier paramètre, sans guillemets.
func installerArgs(lang string) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if e, err := filepath.EvalSymlinks(exe); err == nil {
		exe = e
	}
	a := "/UPDATE"
	if isPortable() {
		a += " /PORTABLE"
	}
	if lang == "en" {
		a += " /EN"
	}
	return a + " /D=" + filepath.Dir(exe), nil
}

// UpdateInfo : résultat d'une vérification.
type UpdateInfo struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Newer     bool   `json:"newer"`
	Page      string `json:"page"`
	Notes     string `json:"notes,omitempty"`
	Published string `json:"published,omitempty"`
	Asset     string `json:"asset,omitempty"`
	AssetURL  string `json:"-"`
	AssetSize int64  `json:"assetSize,omitempty"`
}

var updateClient = &http.Client{Timeout: 20 * time.Second}

// CheckUpdate interroge GitHub.
func CheckUpdate(ctx context.Context) (*UpdateInfo, error) {
	req, _ := http.NewRequestWithContext(ctx, "GET", "https://api.github.com/repos/"+UpdateRepo+"/releases/latest", nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Synkro/"+Version)
	resp, err := updateClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GitHub injoignable : %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		return nil, errors.New("aucune version publiée sur GitHub")
	}
	if resp.StatusCode != 200 {
		// 403/429 : limite de l'API (60 requêtes/heure par adresse IP, souvent partagée en entreprise).
		apiErr := fmt.Errorf("GitHub a répondu %s", resp.Status)
		if resp.Header.Get("X-RateLimit-Remaining") == "0" {
			if t, e := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64); e == nil {
				apiErr = fmt.Errorf("limite de l'API GitHub atteinte jusqu'à %s", time.Unix(t, 0).Format("15:04"))
			}
		}
		u, err := checkUpdateWeb(ctx)
		if err != nil {
			log.Printf("mise à jour : API : %v ; page web : %v", apiErr, err)
			return nil, apiErr
		}
		log.Printf("mise à jour : API : %v ; version lue sur la page web", apiErr)
		return u, nil
	}
	var rel struct {
		Tag       string `json:"tag_name"`
		Page      string `json:"html_url"`
		Body      string `json:"body"`
		Published string `json:"published_at"`
		Assets    []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
			Size int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&rel); err != nil {
		return nil, fmt.Errorf("réponse de GitHub illisible : %v", err)
	}
	u := &UpdateInfo{Current: Version, Latest: strings.TrimPrefix(rel.Tag, "v"), Page: rel.Page, Published: rel.Published}
	if u.Page == "" {
		u.Page = UpdatePage
	}
	if r := []rune(rel.Body); len(r) > 1500 {
		u.Notes = string(r[:1500]) + "…"
	} else {
		u.Notes = rel.Body
	}
	u.Newer = versionLess(Version, u.Latest)
	for _, a := range rel.Assets {
		n := strings.ToLower(a.Name)
		if strings.HasPrefix(n, "synkrosetup") && strings.HasSuffix(n, ".exe") {
			u.Asset, u.AssetURL, u.AssetSize = a.Name, a.URL, a.Size
			break
		}
	}
	return u, nil
}

// checkUpdateWeb : secours sans l'API. La page releases/latest redirige vers
// .../releases/tag/vX.Y.Z ; l'installateur est supposé nommé SynkroSetup-X.Y.Z.exe.
func checkUpdateWeb(ctx context.Context) (*UpdateInfo, error) {
	cl := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, _ := http.NewRequestWithContext(ctx, "HEAD", UpdatePage, nil)
	req.Header.Set("User-Agent", "Synkro/"+Version)
	resp, err := cl.Do(req)
	if err != nil {
		return nil, err
	}
	resp.Body.Close()
	loc := resp.Header.Get("Location")
	i := strings.LastIndex(loc, "/releases/tag/")
	if resp.StatusCode/100 != 3 || i < 0 {
		return nil, fmt.Errorf("réponse inattendue (%s)", resp.Status)
	}
	tag := loc[i+len("/releases/tag/"):]
	if tag == "" {
		return nil, errors.New("aucune version publiée sur GitHub")
	}
	latest := strings.TrimPrefix(tag, "v")
	u := &UpdateInfo{Current: Version, Latest: latest, Page: "https://github.com/" + UpdateRepo + "/releases/tag/" + tag}
	u.Newer = versionLess(Version, latest)
	u.Asset = "SynkroSetup-" + latest + ".exe"
	u.AssetURL = "https://github.com/" + UpdateRepo + "/releases/download/" + tag + "/" + u.Asset
	return u, nil
}

// versionLess : a < b, en comparant les nombres séparés par des points (0.1.10 > 0.1.9).
func versionLess(a, b string) bool {
	pa, pb := strings.Split(strings.TrimPrefix(a, "v"), "."), strings.Split(strings.TrimPrefix(b, "v"), ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(strings.TrimFunc(pa[i], func(r rune) bool { return r < '0' || r > '9' }))
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(strings.TrimFunc(pb[i], func(r rune) bool { return r < '0' || r > '9' }))
		}
		if x != y {
			return x < y
		}
	}
	return false
}

// downloadUpdate télécharge l'installateur dans le dossier temporaire.
func downloadUpdate(ctx context.Context, u *UpdateInfo) (string, error) {
	if u.AssetURL == "" {
		return "", errors.New("pas d'installateur (SynkroSetup-….exe) dans cette version")
	}
	// l'installateur ne peut venir que des versions publiées du dépôt de Synkro
	if !strings.HasPrefix(u.AssetURL, "https://github.com/"+UpdateRepo+"/releases/download/") {
		return "", fmt.Errorf("adresse de téléchargement inattendue : %s", u.AssetURL)
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", u.AssetURL, nil)
	req.Header.Set("User-Agent", "Synkro/"+Version)
	cl := &http.Client{Timeout: 10 * time.Minute}
	resp, err := cl.Do(req)
	if err != nil {
		return "", fmt.Errorf("téléchargement impossible : %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("téléchargement : GitHub a répondu %s", resp.Status)
	}
	dir := filepath.Join(os.TempDir(), "synkro-update")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, filepath.Base(u.Asset))
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	n, err := io.Copy(f, resp.Body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && u.AssetSize > 0 && n != u.AssetSize {
		err = fmt.Errorf("fichier incomplet (%d octets sur %d)", n, u.AssetSize)
	}
	if err != nil {
		os.Remove(path)
		return "", fmt.Errorf("téléchargement : %v", err)
	}
	return path, nil
}

// isPortable : un fichier « portable » est posé à côté de l'exécutable.
func isPortable() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(filepath.Dir(exe), "portable"))
	return err == nil
}

func (s *Server) routesUpdate(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/update/check", func(w http.ResponseWriter, r *http.Request) {
		u, err := CheckUpdate(r.Context())
		s.Store.SetSettings(map[string]string{"lastUpdateCheck": time.Now().Format(time.RFC3339)})
		if err != nil {
			log.Printf("recherche de mise à jour : %v", err)
			writeErr(w, 502, err.Error())
			return
		}
		if u.Newer {
			log.Printf("recherche de mise à jour : version %s disponible (installée : %s)", u.Latest, u.Current)
		}
		writeJSON(w, 200, map[string]any{"current": u.Current, "latest": u.Latest, "newer": u.Newer, "page": u.Page,
			"notes": u.Notes, "published": u.Published, "asset": u.Asset, "assetSize": u.AssetSize,
			"canInstall": RunInstaller != nil && u.AssetURL != "", "portable": isPortable()})
	})
	// page de téléchargement, dans le navigateur par défaut
	mux.HandleFunc("POST /api/update/open-page", func(w http.ResponseWriter, r *http.Request) {
		if err := openLocal(UpdatePage, false); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /api/update/install", func(w http.ResponseWriter, r *http.Request) {
		if RunInstaller == nil {
			writeErr(w, 400, "installation automatique : Windows seulement, dans la fenêtre Synkro")
			return
		}
		for _, j := range s.Store.List() {
			if s.Runner.Busy(j.ID) {
				writeErr(w, 409, "une tâche est en cours : attendez qu'elle soit finie")
				return
			}
		}
		u, err := CheckUpdate(r.Context())
		if err != nil {
			writeErr(w, 502, err.Error())
			return
		}
		if !u.Newer {
			writeErr(w, 409, "Synkro est déjà à jour")
			return
		}
		path, err := downloadUpdate(r.Context(), u)
		if err != nil {
			log.Printf("mise à jour : %v", err)
			writeErr(w, 502, err.Error())
			return
		}
		args, err := installerArgs(s.Store.Settings()["lang"])
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		log.Printf("mise à jour : %s téléchargé, lancement de l'installateur (%s)", path, args)
		if err := RunInstaller(path, args); err != nil {
			writeErr(w, 500, "lancement de l'installateur impossible : "+err.Error())
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
}
