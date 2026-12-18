# Synkro

[🇫🇷 Français](README.md) · 🇬🇧 English

Folder sync and backup software for Windows: folders on this PC or network shares, USB drive or external disk, remote server over SFTP.

> Synkro was written with the help of [Claude](https://claude.ai), Anthropic's AI assistant.

A single executable, `Synkro.exe`: an engine written in Go that serves a web interface, shown in a Windows window (WebView2).

- **Users**: see the user guide [`docs/Synkro-Manual.pdf`](docs/Synkro-Manual.pdf) (also in [Word](docs/Synkro-Manual.docx)). In French: [`docs/Synkro-Manuel.pdf`](docs/Synkro-Manuel.pdf).
- **Install**: download `SynkroSetup-<version>.exe` from the [Releases](../../releases) and run it (installed or portable mode).

The interface is available in French and English (Options › General › Language). The installer is in French.

## Repository layout

```
docs/                    user guide (PDF and Word, French and English)
engine/                  Go sources (engine + interface)
installer/               installer script (NSIS)
```

## Main features

- Three modes: **two-way**, **mirror →** (exact copy, deletions included), **backup →** (never deletes).
- "Three-way" two-way sync: the state of the last run tells a deleted file from a new one. Conflicts: the newest wins, or always left, always right, or manual choice.
- **Analysis before syncing**, with the detailed list of actions, file preview and comparison, actions changeable by right-click.
- **Recycle bin** `.synkro-trash` on each side for every deleted or overwritten file.
- **Safeguard**: sync canceled if one side is suddenly empty; optional limit on the number of changes.
- Atomic copy (temporary file, then rename), modification dates kept, dates fixed when off by 1-2 s (FAT/exFAT).
- USB drives recognized by volume name and serial number, whatever the drive letter.
- **SFTP** with password or private key, host key remembered on first contact, streamed transfers (128 parallel requests per file).
- Pause, resume and **speed change during the transfer**; automatic retry after a network drop.
- Include and exclude filters; exclusion of hidden, system and temporary files and empty folders.
- **Locked files** (Outlook…) read from a Volume Shadow Copy snapshot (Synkro run as administrator). Without the rights, a window offers Retry, Ignore or Cancel, then to restart Synkro as administrator: the task and the following ones resume, and Synkro then offers to go back to normal mode.
- Automatic start: on file change, when a drive or server becomes available, at startup, periodically, at session logoff; **schedules** with date and time; **groups** of tasks run one after the other.
- French and English interface, light or dark theme, icon near the clock.
- Task list encrypted at rest (`data.db`, AES-256-GCM; key in `settings.json`).
- Log for each task (normal, detailed or off, set in the task) and general log `synkrod.log` (off by default, three levels of detail), with a progress summary every minute during long runs.
- **Log rotation**: new file beyond a given size or every N days, number of old files limited (Options).
- **Configuration export / import** (one task, one group or everything), SFTP passwords included only on request, and then in a file that must be password-protected (encrypted); protection is optional otherwise.
- **Start when the Windows session opens** (Options), minimized.
- Options in tabs (General, Window, Locked files, Log, Configuration, Keyboard, About).
- **Updates**: Synkro looks for a new version on GitHub (every week, every month or never), then downloads and installs it on request: Synkro closes, the update runs without any question and Synkro opens again (portable version included).
- "Cancel everything" for a series of tasks, with confirmation; every window that opens brings Synkro to the front.
- **Restore** a backup (right → left) in two steps: analysis with items to leave out, then restore; nothing is deleted on the left. Offered automatically when the source of a mirror is empty or the left folder has disappeared; dedicated dots (dark green OK, purple canceled, raspberry error).
- **Enable / disable a task** (right-click): a disabled task is greyed out and is no longer run, neither by hand nor automatically.
- **Dots**: yellow after an analysis if something remains to be done, green if everything is up to date, white after Clear, grey for a disabled task. F9: restore.
- Optional **hash comparison** (SHA-256) of files with the same size and date.
- Right folder created if missing; "New folder" and rename (F2) in the Browse window.
- No sleep during an analysis or a sync; no slowdown when the window is minimized.
- USB key or disk: 4 simultaneous copies (instead of 24); copies stopped for 2 minutes → "⚠ Copies stuck" and a [blocage] line in the log; 30 "disk not responding" errors in a row → the sync stops by itself.
- **Clear** button (empties the screen) and keyboard navigation in the file list (↑ ↓ ← →).
- Bilingual installer (French / English).

## Building

Requirements: [Go](https://go.dev/dl/) 1.24 or later. The executable's icon and version information are in `engine/cmd/synkrod/rsrc_windows_amd64.syso`.

```powershell
cd engine
$env:GOOS="windows"; $env:GOARCH="amd64"
go build -trimpath -ldflags "-H windowsgui -X main.defaultCmd=window -X synkro/internal/app.Build=2026-12-08_1156" -o Synkro.exe ./cmd/synkrod
```

The version number is `Version` in `engine/internal/app/api.go`: it must match the installer's and the executable's version information (`engine/cmd/synkrod/res/winres.json`, turned into `rsrc_windows_amd64.syso` by [go-winres](https://github.com/tc-hib/go-winres): `go-winres make --in res/winres.json --arch amd64 --out rsrc`).

## Antivirus

Synkro is not digitally signed yet. Microsoft Defender may block it by mistake (automatic "Bearfoos" or "Wacatac" detection).

> ⚠️ **Volume Shadow Copy**: the "Copy locked files" and "Snapshot of the source folder" options create and then delete disk snapshots. Some ransomware does the same, so an antivirus may take Synkro for malware (false positive). Only check these options if you need them.
 If that happens: Windows Security › Virus & threat protection › Protection history › Restore, then add an exclusion for the Synkro folder.

## Building the installer

Requirements: [NSIS](https://nsis.sourceforge.io/) 3. Copy `Synkro.exe` into `installer/`, then:

```powershell
cd installer
makensis -DVERSION=0.1.6 -DEXE=Synkro.exe synkro.nsi
```

Result: `SynkroSetup-0.1.6.exe`. The installer offers installed mode (`C:\Program Files\Synkro`, with administrator permission) or portable mode (`Desktop\Synkro`), detects an existing installation to update it, and registers itself in Settings › Apps for uninstalling.

## Tests

```powershell
cd engine
go test ./...
```

The tests cover two-way sync, conflicts, folder deletions, the safeguard, mirror and backup modes, exclusions, SFTP transfers (in-memory server, simulated latency), speed changes during a copy and log levels.

## Command line

The executable also accepts commands (useful with the Windows Task Scheduler):

```powershell
Synkro.exe list                  # list the tasks
Synkro.exe analyze "Task name"   # what would be done
Synkro.exe sync "Task name"      # sync now
Synkro.exe serve --port 47836    # server only, interface in the browser
```

Option `--data FOLDER` chooses the data folder. Since the executable is built as a windowed application, its messages are not shown in the console.

## Architecture

```
engine/
  cmd/synkrod/        entry point: window | serve | list | analyze | sync;
                      WebView2 window, instance lock, Windows shortcuts
  internal/vfs/       file systems (local, SFTP)
  internal/drives/    drives and volumes (USB drives by serial number)
  internal/syncer/    algorithm: read → plan → execute → new state;
                      pause, speed, retries, recycle bin
  internal/app/       encrypted storage, task execution, schedules,
                      HTTP API, log, interface (ui/: index.html, app.js,
                      i18n.js, style.css)
installer/
  synkro.nsi          NSIS installer (installed / portable / update)
  LISEZMOI.txt        summary shown at the end of installation (French)
```

The API listens only on `127.0.0.1`. Every call requires a random token generated at startup (`X-Synkro-Token` header), and the Host header is checked (protection against DNS rebinding).

## Data

- Installed mode: `%APPDATA%\Synkro`.
- Portable mode: `synkro-data` next to `Synkro.exe` (turned on by an empty `portable` file).
- Logs: `logs` subfolder of the data. A `debug` file next to the executable forces the detailed log level.
