# File View

File View is a portable file organizer built with [MyGo](https://mygo.run) (Go, native UI — no WebView, no runtime dependencies). It groups the files in a folder under titled sections, and can generate those sections from **profiles**: reusable, ordered rules that map file-name patterns to section titles.

## Features

- Open a folder by dropping it on the window or using **Select Folder…**; recent folders are remembered.
- Files are listed under section headers; drag rows to reorganize, drag headers to reorder sections.
- Double-click a header or press F2 to rename the selected section (Enter also edits on macOS); **×** deletes a section (its files move to the previous section).
- Double-click a file, press Ctrl+O (Cmd+O on macOS), or press Enter on Windows/Linux to open the selected file. Ctrl+N adds a section, Ctrl+Backspace goes back.
- Select several rows with Shift+Up/Down or Ctrl+click; Alt+Up/Down moves the selected block. Clicking blank space clears the selection.
- Changes are saved to `file_groups.yaml` in the folder — the same format the old Python app and the PowerShell scripts wrote, so existing folders keep working.
- The folder is watched: files added or removed outside the app appear or disappear live.
- **Profiles** (the new feature): a profile is an ordered list of rules `pattern → section title`. Patterns use PowerShell `-like` wildcards (`*`, `?`, `[a-z]`), case-insensitive, matched against the whole file name. First match wins; files matching no rule stay in the untitled default group.
- **Apply Profile…**: preview the result (sections / grouped / ungrouped counts) and write `file_groups.yaml`. Files in the current folder follow the profile rules; each subfolder becomes its own section.
- Manage profiles in-app: create, edit (reorder rules, add, delete), duplicate, delete. Profiles are seeded from the legacy RTPCS and VRMS scripts on first run.
- Follows the system light/dark theme automatically.
- Checks for signed updates at launch in parallel with window startup, downloads and stages a newer version automatically, and shows a pale-purple restart icon when ready. Clicking it restarts directly into the update and returns to the same folder or screen.
- Icons from [Kubai Icons](https://icons.kubai.design) (MIT) and [Lucide](https://lucide.dev) (ISC), embedded as SVG and drawn by MyGo — they follow the text color and theme automatically.

## Where data lives (portable)

- `file_groups.yaml` — in each organized folder.
- `profiles.json` — profiles and recent folders, stored **next to the executable**. Every save also mirrors to the user config directory (`%AppData%\File View`), so recents and profiles survive rebuilds and moving the exe; if the exe-side store is missing or its folder is read-only, the mirror takes over.

## Development

Requires Go 1.27+. Native UI needs no Bun, no frontend build.

```
go tool mygo dev      # develop: rebuilds and relaunches on file changes
go tool mygo build    # package: build/windows-amd64/File View.exe
go test ./...         # model + profile engine tests
```

Release builds with updates need the private signing key outside the repository in `MYGO_UPDATER_PRIVATE_KEY`. The matching public key is in `mygo.json`; keep the private key backed up, as installed apps only accept updates signed with it.

## Layout

```
main.go                        minimal entry point
internal/app/                  window, screens, profiles, icons and UI tests
internal/app/assets/           embedded SVG icons
internal/model/                file_groups.yaml read/write (format-compatible)
internal/profile/              rules, matcher, store, apply engine
internal/profile/scripts/      legacy PowerShell profile scripts
assets/                        app and folder icon assets
resources/icon.png             app icon
```

## License

Same as the original project.
