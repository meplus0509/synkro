Synkro — folder synchronization and backup
==========================================

Synkro keeps two folders identical, or backs one up to the other:
folders on this PC, USB key or external disk, remote server over SFTP.

What it does
------------
- Analysis first: the list of what would be copied, deleted or in conflict,
  before anything is touched.
- Modes: mirror, backup (one way) or two-way synchronization.
- Recycle bin: replaced or deleted files are set aside in a .synkro-trash
  folder, recoverable.
- Scheduling, start at startup, at logoff, or when a file changes; groups of
  tasks run one after the other.
- Locked files (Outlook…) copied thanks to Windows snapshots (by running
  Synkro as administrator).
- Pause, resume and speed change during transfers.
- Restore of a backup, choosing what to restore; content comparison by hash; no sleep
  during a synchronization.

Installed or portable mode
--------------------------
- Installed: Synkro.exe in the chosen folder; your tasks and settings in
  %APPDATA%\Synkro. Uninstall from Windows Settings › Apps.
- Portable: everything stays in the chosen folder (a USB key for example);
  tasks and settings in the synkro-data subfolder. The "portable" file next to
  Synkro.exe turns this mode on. To remove it, delete the folder.

First start
-----------
The Options window opens: language, units, theme, icon near the clock, log
(log files). It stays available afterwards with the Options button (Ctrl+,).
F1 key: list of keyboard shortcuts.

Log
---
Off by default. Turn it on in Options › Log in case of trouble: the file
synkrod.log is in the "logs" subfolder of the data.
