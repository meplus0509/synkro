package app

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/scrypt"
)

// Export et import de la configuration : une tâche, un groupe ou tout (tâches,
// groupes, planifications et réglages), dans un fichier JSON lisible.
// Les mots de passe SFTP n'y sont mis que si on le demande (ils sont alors en clair).

const configMagic = "synkro-configuration"

type ConfigFile struct {
	Synkro    string            `json:"synkro"`
	Format    int               `json:"format"`
	Version   string            `json:"version"`
	Exported  time.Time         `json:"exported"`
	Machine   string            `json:"machine,omitempty"`
	All       bool              `json:"all"`       // toute la configuration (sinon une partie des tâches)
	Passwords bool              `json:"passwords"` // mots de passe SFTP inclus (en clair)
	Jobs      []Job             `json:"jobs"`
	Groups    []string          `json:"groups,omitempty"`
	Schedules []Schedule        `json:"schedules,omitempty"`
	Settings  map[string]string `json:"settings,omitempty"`
	// Encrypted : contenu (tâches, groupes, planifications, réglages) chiffré par
	// un mot de passe choisi à l'export ; les champs ci-dessus sont alors vides
	Encrypted *Sealed `json:"encrypted,omitempty"`
}

// Sealed : données chiffrées en AES-256-GCM, clé tirée du mot de passe par scrypt.
type Sealed struct {
	KDF   string `json:"kdf"` // "scrypt"
	N     int    `json:"n"`
	R     int    `json:"r"`
	P     int    `json:"p"`
	Salt  string `json:"salt"`
	Nonce string `json:"nonce"`
	Data  string `json:"data"`
}

// contenu protégé d'un fichier exporté
type sealedBody struct {
	Jobs      []Job             `json:"jobs"`
	Groups    []string          `json:"groups,omitempty"`
	Schedules []Schedule        `json:"schedules,omitempty"`
	Settings  map[string]string `json:"settings,omitempty"`
}

// ErrBadPassword : mot de passe du fichier exporté incorrect.
var ErrBadPassword = errors.New("mot de passe incorrect")

// Seal chiffre le contenu du fichier avec le mot de passe donné.
func (cf *ConfigFile) Seal(password string) error {
	if len(password) < 4 {
		return errors.New("mot de passe trop court (4 caractères au moins)")
	}
	body, _ := json.Marshal(sealedBody{cf.Jobs, cf.Groups, cf.Schedules, cf.Settings})
	sl := &Sealed{KDF: "scrypt", N: 1 << 15, R: 8, P: 1}
	salt, nonce := make([]byte, 16), make([]byte, 12)
	rand.Read(salt)
	rand.Read(nonce)
	key, err := scrypt.Key([]byte(password), salt, sl.N, sl.R, sl.P, 32)
	if err != nil {
		return err
	}
	blk, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(blk)
	sl.Salt, sl.Nonce = base64.StdEncoding.EncodeToString(salt), base64.StdEncoding.EncodeToString(nonce)
	sl.Data = base64.StdEncoding.EncodeToString(gcm.Seal(nil, nonce, body, []byte(configMagic)))
	cf.Encrypted, cf.Jobs, cf.Groups, cf.Schedules, cf.Settings = sl, nil, nil, nil, nil
	return nil
}

// Open déchiffre un fichier protégé par mot de passe.
func (cf *ConfigFile) Open(password string) error {
	sl := cf.Encrypted
	if sl == nil {
		return nil
	}
	if sl.KDF != "scrypt" || sl.N < 1024 || sl.N > 1<<20 || sl.R < 1 || sl.R > 32 || sl.P < 1 || sl.P > 16 {
		return errors.New("chiffrement du fichier inconnu")
	}
	salt, e1 := base64.StdEncoding.DecodeString(sl.Salt)
	nonce, e2 := base64.StdEncoding.DecodeString(sl.Nonce)
	data, e3 := base64.StdEncoding.DecodeString(sl.Data)
	if e1 != nil || e2 != nil || e3 != nil || len(nonce) != 12 {
		return errors.New("fichier chiffré abîmé")
	}
	key, err := scrypt.Key([]byte(password), salt, sl.N, sl.R, sl.P, 32)
	if err != nil {
		return err
	}
	blk, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(blk)
	plain, err := gcm.Open(nil, nonce, data, []byte(configMagic))
	if err != nil {
		return ErrBadPassword
	}
	var b sealedBody
	if err := json.Unmarshal(plain, &b); err != nil {
		return errors.New("fichier chiffré illisible")
	}
	cf.Jobs, cf.Groups, cf.Schedules, cf.Settings, cf.Encrypted = b.Jobs, b.Groups, b.Schedules, b.Settings, nil
	return nil
}

// réglages propres à ce PC ou à l'affichage, jamais exportés
var localSettings = map[string]bool{"groupsClosed": true, "sideWidth": true, "autostart": true}

// Export prépare le fichier : ids vide = toute la configuration.
func (s *Store) Export(ids []string, passwords bool) (ConfigFile, error) {
	host, _ := os.Hostname()
	cf := ConfigFile{Synkro: configMagic, Format: 1, Version: Version, Exported: time.Now().Round(time.Second),
		Machine: host, All: len(ids) == 0, Passwords: passwords}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	groups := map[string]bool{}
	for _, j := range s.List() {
		if !cf.All && !want[j.ID] {
			continue
		}
		full, err := s.Get(j.ID)
		if err != nil {
			return cf, err
		}
		full.LastRun, full.LastResult, full.LastScan = time.Time{}, "", [2]int{}
		for _, e := range []*Endpoint{&full.Left, &full.Right} {
			if e.SFTP != nil && !passwords {
				c := *e.SFTP
				c.Password, c.KeyPassphrase = "", ""
				e.SFTP = &c
			}
		}
		for _, g := range full.Groups {
			groups[g] = true
		}
		cf.Jobs = append(cf.Jobs, full)
	}
	if len(cf.Jobs) == 0 && !cf.All {
		return cf, errors.New("aucune tâche à exporter")
	}
	for _, g := range s.Groups() {
		if cf.All || groups[g] {
			cf.Groups = append(cf.Groups, g)
		}
	}
	for _, p := range s.Schedules() {
		if cf.All || (p.Kind == "job" && want[p.Ref]) {
			p.LastRun, p.Note = time.Time{}, ""
			cf.Schedules = append(cf.Schedules, p)
		}
	}
	if cf.All {
		cf.Settings = map[string]string{}
		for k, v := range s.Settings() {
			if !localSettings[k] {
				cf.Settings[k] = v
			}
		}
	}
	return cf, nil
}

// ExportFileName : nom proposé pour le fichier exporté.
func ExportFileName(cf ConfigFile) string {
	name := "configuration"
	if !cf.All && len(cf.Jobs) == 1 {
		name = cf.Jobs[0].Name
	} else if !cf.All {
		name = fmt.Sprintf("%d taches", len(cf.Jobs))
	}
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return '_'
		}
		return r
	}, name)
	return fmt.Sprintf("Synkro - %s - %s.json", name, time.Now().Format("2006-01-02"))
}

// WriteExport écrit le fichier dans le dossier choisi (sans écraser un fichier existant).
func WriteExport(dir string, cf ConfigFile) (string, error) {
	return WriteExportAs(dir, cf, ExportFileName(cf))
}

// WriteExportAs : comme WriteExport, avec le nom de fichier choisi (calculé avant
// le chiffrement, qui retire la liste des tâches).
func WriteExportAs(dir string, cf ConfigFile, fileName string) (string, error) {
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return "", fmt.Errorf("dossier introuvable : %s", dir)
	}
	b, err := json.MarshalIndent(cf, "", "  ")
	if err != nil {
		return "", err
	}
	base := strings.TrimSuffix(fileName, ".json")
	p := filepath.Join(dir, base+".json")
	for i := 2; ; i++ {
		if _, err := os.Stat(p); err != nil {
			break
		}
		p = filepath.Join(dir, fmt.Sprintf("%s (%d).json", base, i))
	}
	return p, os.WriteFile(p, b, 0o600)
}

// ImportOptions : ce qu'on reprend du fichier.
type ImportOptions struct {
	Jobs     []string `json:"jobs"`     // identifiants (dans le fichier) des tâches à importer ; vide = toutes
	Replace  bool     `json:"replace"`  // remplacer une tâche de même nom (sinon : ajoutée avec un autre nom)
	Settings bool     `json:"settings"` // reprendre aussi les réglages (fichier « toute la configuration »)
}

type ImportResult struct {
	Added        []string `json:"added"`
	Replaced     []string `json:"replaced"`
	Renamed      []string `json:"renamed"`      // « ancien nom → nouveau nom »
	NeedPassword []string `json:"needPassword"` // tâches SFTP sans mot de passe ni clé
	Groups       int      `json:"groups"`
	Schedules    int      `json:"schedules"`
	Settings     bool     `json:"settings"`
	Warnings     []string `json:"warnings,omitempty"`
}

// ParseConfig lit et vérifie un fichier exporté.
func ParseConfig(b []byte) (ConfigFile, error) {
	var cf ConfigFile
	if err := json.Unmarshal(b, &cf); err != nil {
		return cf, fmt.Errorf("fichier illisible : %v", err)
	}
	if cf.Synkro != configMagic {
		return cf, errors.New("ce fichier n'est pas une configuration exportée par Synkro")
	}
	if cf.Format > 1 {
		return cf, fmt.Errorf("fichier créé par une version plus récente de Synkro (%s) : mettez Synkro à jour", cf.Version)
	}
	return cf, nil
}

// Import ajoute les tâches du fichier (et leurs groupes et planifications).
func (s *Store) Import(cf ConfigFile, opt ImportOptions) (ImportResult, error) {
	res := ImportResult{Added: []string{}, Replaced: []string{}, Renamed: []string{}, NeedPassword: []string{}}
	want := map[string]bool{}
	for _, id := range opt.Jobs {
		want[id] = true
	}
	// groupes utilisés par les tâches importées (ou tous, pour une configuration complète)
	used := map[string]bool{}
	for _, j := range cf.Jobs {
		if len(want) == 0 || want[j.ID] {
			for _, g := range j.Groups {
				used[g] = true
			}
		}
	}
	for _, g := range cf.Groups {
		if !used[g] && !(cf.All && len(want) == 0) {
			continue
		}
		if !hasGroupFold(s.Groups(), g) {
			if err := s.EditGroup("create", g, ""); err == nil {
				res.Groups++
			}
		}
	}
	existing := map[string]Job{}
	for _, j := range s.List() {
		existing[strings.ToLower(j.Name)] = j
	}
	idMap := map[string]string{}
	for _, j := range cf.Jobs {
		if len(want) > 0 && !want[j.ID] {
			continue
		}
		old := j.ID
		groups := j.Groups
		j.ID, j.LastRun, j.LastResult, j.LastScan = "", time.Time{}, "", [2]int{}
		if cur, ok := existing[strings.ToLower(j.Name)]; ok {
			if opt.Replace {
				j.ID = cur.ID
				// mot de passe absent du fichier : on garde celui déjà enregistré
				keepSecret(&j.Left, cur.Left)
				keepSecret(&j.Right, cur.Right)
			} else {
				orig := j.Name
				for i := 2; ; i++ {
					j.Name = fmt.Sprintf("%s (%d)", orig, i)
					if _, dup := existing[strings.ToLower(j.Name)]; !dup {
						break
					}
				}
				res.Renamed = append(res.Renamed, orig+" → "+j.Name)
			}
		}
		saved, err := s.Save(j)
		if err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("« %s » non importée : %v", j.Name, err))
			continue
		}
		existing[strings.ToLower(saved.Name)] = saved
		idMap[old] = saved.ID
		if j.ID != "" {
			res.Replaced = append(res.Replaced, saved.Name)
		} else {
			res.Added = append(res.Added, saved.Name)
		}
		for _, g := range groups {
			if hasGroupFold(s.Groups(), g) {
				s.JobGroup(saved.ID, "add", g)
			}
		}
		for _, e := range []Endpoint{saved.Left, saved.Right} {
			if e.SFTP != nil && e.SFTP.Password == "" && e.SFTP.KeyFile == "" {
				res.NeedPassword = append(res.NeedPassword, saved.Name)
				break
			}
		}
	}
	// planifications des tâches importées (et des groupes, pour une configuration complète)
	have := map[string]bool{}
	for _, p := range s.Schedules() {
		have[p.Kind+"|"+p.Ref+"|"+p.Repeat+"|"+p.At.Format(time.RFC3339)] = true
	}
	for _, p := range cf.Schedules {
		switch {
		case p.Kind == "job":
			id, ok := idMap[p.Ref]
			if !ok {
				continue
			}
			p.Ref = id
		case p.Kind == "group":
			if !(cf.All && len(want) == 0) || (p.Ref != GroupAll && !hasGroupFold(s.Groups(), p.Ref)) {
				continue
			}
		default:
			continue
		}
		key := p.Kind + "|" + p.Ref + "|" + p.Repeat + "|" + p.At.Format(time.RFC3339)
		if have[key] {
			continue
		}
		enabled := p.Enabled
		np, err := s.AddSchedule(p)
		if err != nil {
			res.Warnings = append(res.Warnings, "planification non reprise : "+err.Error())
			continue
		}
		if !enabled {
			s.EditSchedule(np.ID, &enabled, false)
		}
		have[key] = true
		res.Schedules++
	}
	if opt.Settings && cf.All && len(cf.Settings) > 0 {
		in := map[string]string{}
		for k, v := range cf.Settings {
			if !localSettings[k] {
				in[k] = v
			}
		}
		if _, err := s.SetSettings(in); err == nil {
			res.Settings = true
		}
	}
	return res, nil
}

func keepSecret(in *Endpoint, cur Endpoint) {
	if in.SFTP == nil || cur.SFTP == nil {
		return
	}
	c := *in.SFTP
	if c.Password == "" && cur.SFTP.Password != "" {
		c.Password = SecretMask // Save reprend le mot de passe enregistré
	}
	if c.KeyPassphrase == "" && cur.SFTP.KeyPassphrase != "" {
		c.KeyPassphrase = SecretMask
	}
	in.SFTP = &c
}

func hasGroupFold(list []string, g string) bool {
	for _, x := range list {
		if strings.EqualFold(x, g) {
			return true
		}
	}
	return false
}
