# Synkro

🇫🇷 Français · [🇬🇧 English](README.en.md)

Logiciel de synchronisation et de sauvegarde de dossiers pour Windows : dossiers de ce PC ou partages réseau, clé USB ou disque externe, serveur distant en SFTP.

> Synkro a été écrit avec l'aide de [Claude](https://claude.ai), l'assistant IA d'Anthropic.

Un seul exécutable, `Synkro.exe` : un moteur écrit en Go qui sert une interface web, affichée dans une fenêtre Windows (WebView2).

- **Utilisateurs** : voir le manuel d'utilisation [`docs/Synkro-Manuel.pdf`](docs/Synkro-Manuel.pdf) (aussi en [Word](docs/Synkro-Manuel.docx)). En anglais : [`docs/Synkro-Manual.pdf`](docs/Synkro-Manual.pdf).
- **Installer** : télécharger `SynkroSetup-<version>.exe` dans les [Releases](../../releases) et le lancer (mode installé ou portable).

## Contenu du dossier

```
docs/                    manuel d'utilisation (PDF et Word, français et anglais)
engine/                  sources Go (moteur + interface)
installer/               script de l'installateur (NSIS)
```

## Fonctions principales

- Trois modes : **bidirectionnel**, **miroir →** (copie exacte, suppressions comprises), **sauvegarde →** (jamais de suppression).
- Bidirectionnel « à trois voies » : l'état du dernier passage distingue un fichier supprimé d'un fichier nouveau. Conflits : la plus récente gagne, ou toujours gauche, toujours droite, ou choix manuel.
- **Analyse avant synchro**, avec la liste détaillée des actions, aperçu et comparaison des fichiers, actions modifiables au clic droit.
- **Corbeille** `.synkro-trash` de chaque côté pour tout fichier supprimé ou écrasé.
- **Garde-fou** : synchro annulée si un côté est soudain vide ; limite optionnelle du nombre de modifications.
- Copie atomique (fichier temporaire puis renommage), dates de modification conservées, correction des dates à 1-2 s près (FAT/exFAT).
- Clés USB reconnues par nom et numéro de série de volume, quelle que soit la lettre de lecteur.
- **SFTP** par mot de passe ou clé privée, clé d'hôte mémorisée au premier contact, transferts en flux (128 requêtes en parallèle par fichier).
- Pause, reprise et **changement de vitesse pendant le transfert** ; réessai automatique après coupure.
- Filtres d'inclusion et d'exclusion ; exclusion des fichiers cachés, système, temporaires, dossiers vides.
- **Fichiers verrouillés** (Outlook…) lus dans un instantané Volume Shadow Copy (Synkro lancé en administrateur). Sans les droits, une fenêtre propose Recommencer, Ignorer ou Annuler, puis de relancer Synkro en administrateur : la tâche et les suivantes reprennent, et Synkro propose ensuite de revenir en mode normal.
- Lancement automatique : sur changement de fichier, à la connexion d'une clé ou d'un serveur, au démarrage, périodiquement, à la fermeture de session ; **planifications** à date et heure ; **groupes** de tâches lancées à la suite.
- Interface en français et en anglais, thème clair ou sombre, icône près de l'horloge.
- Liste des tâches chiffrée au repos (`data.db`, AES-256-GCM ; clé dans `settings.json`).
- Journal de chaque tâche (normal, détaillé ou désactivé, réglé dans la tâche) et journal général `synkrod.log` (désactivé par défaut, trois niveaux de détail), avec un résumé d'avancement chaque minute pendant les passages longs.
- **Rotation des journaux** : nouveau fichier au-delà d'une taille ou tous les N jours, anciens fichiers limités en nombre (Options).
- **Export / import de la configuration** (une tâche, un groupe ou tout), mots de passe SFTP inclus seulement si on le demande, et alors dans un fichier obligatoirement protégé par un mot de passe (chiffré) ; protection facultative sinon.
- **Lancement à l'ouverture de session Windows** (Options), fenêtre réduite.
- Options en onglets (Général, Fenêtre, Fichiers verrouillés, Journal, Configuration, Clavier, À propos).
- **Mises à jour** : Synkro cherche une nouvelle version sur GitHub (chaque semaine, chaque mois ou jamais), puis la télécharge et l'installe si on le demande : Synkro se ferme, la mise à jour se fait sans question et Synkro se rouvre (version portable comprise).
- « Tout annuler » une série de tâches avec confirmation ; chaque fenêtre qui s'ouvre fait passer Synkro au premier plan.
- **Restauration** d'une sauvegarde (droite → gauche) en deux temps : analyse avec les éléments à écarter, puis restauration ; rien n'est supprimé à gauche. Proposée d'elle-même quand la source d'un miroir est vide ou que le dossier de gauche a disparu ; pastilles dédiées (vert foncé OK, violet annulée, framboise erreur).
- **Activer / désactiver une tâche** (clic droit) : une tâche désactivée est grisée et n'est plus lancée, ni à la main ni automatiquement.
- **Pastilles** : jaune après une analyse s'il reste quelque chose à faire, verte si tout est à jour, blanche après Effacer, grise pour une tâche désactivée. F9 : restaurer.
- **Comparaison par empreinte** (SHA-256) des fichiers de même taille et même date, en option.
- Création du dossier de droite s'il n'existe pas ; « Nouveau dossier » et renommage (F2) dans la fenêtre Parcourir.
- Pas de mise en veille pendant une analyse ou une synchronisation ; pas de ralentissement quand la fenêtre est réduite.
- Clé ou disque USB : 4 copies simultanées (au lieu de 24) ; copies arrêtées depuis 2 minutes → « ⚠ Copies bloquées » et ligne [blocage] dans le journal ; 30 erreurs « disque qui ne répond plus » à la suite → la synchro s'arrête d'elle-même.
- Bouton **Effacer** (vide l'écran) et navigation au clavier dans la liste des fichiers (↑ ↓ ← →).
- Installateur bilingue (français / anglais).

## Compiler

Prérequis : [Go](https://go.dev/dl/) 1.24 ou plus récent. L'icône de l'exécutable est dans `engine/cmd/synkrod/rsrc_windows_amd64.syso`.

```powershell
cd engine
$env:GOOS="windows"; $env:GOARCH="amd64"
go build -trimpath -ldflags "-H windowsgui -X main.defaultCmd=window -X synkro/internal/app.Build=2026-12-08_1156" -o Synkro.exe ./cmd/synkrod
```

Le numéro de version est `Version` dans `engine/internal/app/api.go` : il doit correspondre à celui de l'installateur et à celui des informations de l'exécutable (`engine/cmd/synkrod/res/winres.json`, transformé en `rsrc_windows_amd64.syso` par [go-winres](https://github.com/tc-hib/go-winres) : `go-winres make --in res/winres.json --arch amd64 --out rsrc`).

## Antivirus

Synkro n'est pas encore signé numériquement. Microsoft Defender peut le bloquer par erreur (détection automatique « Bearfoos » ou « Wacatac »).

> ⚠️ **Volume Shadow Copy** : les options « Copier les fichiers verrouillés » et « Instantané du dossier source » créent puis suppriment des instantanés du disque. Certains rançongiciels font la même chose, si bien qu'un antivirus peut prendre Synkro pour un logiciel malveillant (fausse alerte). Ne cochez ces options que si vous en avez besoin.
 En cas de blocage : Sécurité Windows › Protection contre les virus et menaces › Historique de protection › Restaurer, puis une exclusion pour le dossier de Synkro.

## Créer l'installateur

Prérequis : [NSIS](https://nsis.sourceforge.io/) 3. Copier `Synkro.exe` dans `installer/`, puis :

```powershell
cd installer
makensis -DVERSION=0.1.6 -DEXE=Synkro.exe synkro.nsi
```

Résultat : `SynkroSetup-0.1.6.exe`. L'installateur propose le mode installé (`C:\Program Files\Synkro`, avec autorisation administrateur) ou portable (`Bureau\Synkro`), détecte une installation existante pour la mettre à jour, et s'inscrit dans Paramètres › Applications pour la désinstallation.

## Tests

```powershell
cd engine
go test ./...
```

Les tests couvrent la synchro bidirectionnelle, les conflits, les suppressions de dossiers, le garde-fou, les modes miroir et sauvegarde, les exclusions, les transferts SFTP (serveur en mémoire, latence simulée), le changement de vitesse en cours de copie et les niveaux du journal.

## Ligne de commande

L'exécutable accepte aussi des commandes (utile pour le Planificateur de tâches Windows) :

```powershell
Synkro.exe list                       # liste des tâches
Synkro.exe analyze "Nom de la tâche"  # ce qui serait fait
Synkro.exe sync "Nom de la tâche"     # synchronise maintenant
Synkro.exe serve --port 47836         # serveur seul, interface dans le navigateur
```

Option `--data DOSSIER` pour choisir le dossier de données. L'exécutable étant compilé en application fenêtrée, ses messages ne s'affichent pas dans la console.

## Architecture

```
engine/
  cmd/synkrod/        point d'entrée : window | serve | list | analyze | sync ;
                      fenêtre WebView2, verrou d'instance, raccourcis Windows
  internal/vfs/       systèmes de fichiers (local, SFTP)
  internal/drives/    lecteurs et volumes (clés USB par numéro de série)
  internal/syncer/    algorithme : lecture → plan → exécution → nouvel état ;
                      pause, vitesse, réessais, corbeille
  internal/app/       stockage chiffré, exécution des tâches, planifications,
                      API HTTP, journal, interface (ui/ : index.html, app.js,
                      i18n.js, style.css)
installer/
  synkro.nsi          installateur NSIS (installé / portable / mise à jour)
  LISEZMOI.txt        résumé affiché à la fin de l'installation
```

L'API écoute uniquement sur `127.0.0.1`. Chaque appel exige un jeton aléatoire généré au démarrage (en-tête `X-Synkro-Token`), et l'en-tête Host est vérifié (protection contre le DNS rebinding).

## Données

- Mode installé : `%APPDATA%\Synkro`.
- Mode portable : `synkro-data` à côté de `Synkro.exe` (activé par un fichier vide `portable`).
- Journaux : sous-dossier `logs` des données. Un fichier `debug` à côté de l'exécutable force le niveau de journal détaillé.
