# Sadaqah-E-Jariyah Search

`sej-search` is a keyboard-driven terminal browser for the [Sadaqah-E-Jariyah archive](https://sadaqah-e-jariyah.pages.dev/). Find course notes, past papers, and other files by course code, semester, section, or filename. Download a single file or select a range and queue them together.

![Archive filtered to CHC2012 PDFs, with the selected exam paper’s course, size, section, and semester in the details pane](docs/screenshots/archive.png)

## Build and run

You’ll need **Go 1.24.2 or newer**. Use a [Nerd Font](https://www.nerdfonts.com/) in your terminal to display the file-type and navigation icons.

```sh
git clone https://github.com/sid314/sej-search.git
cd sej-search
go mod download all
go build -o sej-search .
./sej-search
```

The first launch fetches the archive index. Downloads go to `~/Downloads` by default. To use a different directory for one session, run `./sej-search -dir ./papers`.

## Find your first paper

1. The app starts in search mode. Type `course:CHC2012 ext:pdf` and press **Enter** to browse the matches.
2. Move with **j/k** or the arrow keys. Press **Enter** to download, or **o** to download and open the file. **Shift+Enter** also opens it in terminals that distinguish it from Enter.
3. Press **/** to edit the search. Combine ordinary text with filters, for example `sem:3 section:PYQs ext:pdf mid`. **Tab** and **Shift+Tab** cycle completions for the last filter name or value.

| While browsing | Action |
| --- | --- |
| `v`, then `j` / `k` | Select a range. `Enter` queues the selection; `Esc` cancels it. |
| `gg` / `G` | Jump to the first / last result. |
| `Ctrl+S` | Name and save the exact search string, even while typing. |
| `:` | Open the command palette. Tab completes; Enter runs. |
| `?` / `F1` | Open the keyboard guide. Use `F1` while typing. |
| `:q` | Quit. |

![Keyboard guide with cards for browsing, search filters, local downloads, and commands](docs/screenshots/help.png)

## Commands

| Command | Use |
| --- | --- |
| `:downloads` | Browse tracked local copies, including offline. `o` opens a file; `d` clears history entries whose files are missing. |
| `:queue` | Inspect active, waiting, and failed downloads. `d` cancels or removes an item; `r` retries a failure. |
| `:bookmarks` | Apply a saved search with Enter or remove it with `d`. |
| `:update` | Refresh the archive index immediately. |
| `:settings` | Change the download directory, index refresh interval, filename format, theme, or opener for a file extension. |
| `:colorscheme dracula` | Switch themes. Choices: `latte`, `frappe`, `macchiato`, `mocha`, `everforest`, `dracula`, and `gruvbox`. |
| `:help` | Show the keyboard guide. |

## Local files and offline use

- **Index:** The catalog is cached in your OS user cache directory under `sej-search/files.json`. It refreshes every 24 hours by default. If a refresh fails, the last valid index remains searchable.
- **Settings and bookmarks:** Stored in `~/.config/sej-search/config.json`. Course codes and titles are included in download filenames by default. In `:settings`, add an opener such as `.pdf = evince`, or leave the extension unmapped to use the system default.
- **Download history:** A `↓` beside a result means it was downloaded before. Records in `~/.config/sej-search/downloads/` store the archive path, local path, and SHA-256 hash. The app verifies the local copy before reusing it. If it’s missing or changed, downloading from the archive saves a fresh copy without overwriting an edited file.
