# Todo Calendar (Windows Desktop — Go + Wails)

A fast, offline-first personal todo list and calendar for Windows, built with **Go**, **Wails v2**, **SQLite** (pure Go via `modernc.org/sqlite`, zero CGo), and a lightweight **Vanilla TypeScript + Vite** frontend.

Based on [Todo calendar app build spec (1).md](Todo%20calendar%20app%20build%20spec%20(1).md).

## What's Included

- **Todo List**
  - Views: **Home** (calendar + task panel), **Task List** (every task, dated or not), **Today**, **Calendar** (full width), **Overdue** (from Task List), **Search**
  - **My Lists:** create your own lists and optionally put any task in one; deleting a list keeps its tasks
  - Sort by your own order, date, priority, or name
  - Three date types: **Specific day**, **Deadline**, and **Range** (start → end)
  - Progress tracking: **Done**, **Left**, and **Overdue** counts for today
  - Repeating tasks (`daily`, `weekly`, `monthly`, `yearly`) preserving range span & shifting reminders
  - Reminders checked by a lightweight background Go scheduler (30s interval, in-app toast banner)
  - Priority levels (`low`, `medium`, `high`), short notes, drag-to-reorder (persisted `sort_order`), live search
- **Calendar**
  - Large, clear month grid sharing the same SQLite tasks as the todo list
  - **Inline fast add:** click empty space in any day cell, type, press `Enter` — no popup dialog
  - Multi-day range tasks stretch across their days per week row
  - Adjustable day width: drag a weekday header edge, or use the − / Fit / + buttons
  - Instant switch between **Gregorian** and **Ethiopian** calendars (bidirectional JDN math with Pagume & leap years, optional secondary date)
- **Offline-first SQLite & Sync Readiness**
  - Local DB stored at `%APPDATA%\TodoCalendar\data.db` (WAL mode, soft deletes, `dirty` sync flag, UUID v4 IDs)
  - Full JSON backup export from Settings
  - [`supabase/schema.sql`](supabase/schema.sql) with PostgreSQL tables, `updated_at` triggers, and RLS policies
  - [`.github/workflows/keep-alive.yml`](.github/workflows/keep-alive.yml) & [`.github/workflows/backup.yml`](.github/workflows/backup.yml) ready for Supabase free-tier keep-alive and weekly backups
- **Calm UI & Keyboard Shortcuts**
  - Minimal light/dark/system palette, zero heavy frameworks or flashy animations
  - `1` Home · `2` Task List · `3` Today · `4` Calendar · `B` Hide/show sidebar · `/` Search · `N` Quick add · `C` Toggle Gregorian/Ethiopian · `Esc` Cancel/Close

## Requirements

- **Go** 1.24+ (no CGo / gcc required)
- **Node.js** 18+ and npm
- **WebView2 Runtime** (pre-installed on Windows 11 and modern Windows 10)
- **Wails v2 CLI**:
  ```powershell
  go install github.com/wailsapp/wails/v2/cmd/wails@latest
  ```
  Ensure `$(go env GOPATH)\bin` is on your `PATH`.

## Development

```powershell
# Run Go backend tests
go test -v ./internal/...

# Run in Wails live-dev mode
wails dev
```

## Build Windows Executable

```powershell
cd frontend; npm run build; cd ..
go build -tags "desktop,production" -ldflags "-w -s -H windowsgui" -buildvcs=false -o build\bin\TodoCalendar.exe .
```

The standalone executable is written to `build/bin/TodoCalendar.exe`.

The app icon comes from `build/windows/icon.ico` and is embedded through `rsrc_windows_amd64.syso`. After changing the icon, regenerate it:

```powershell
go run github.com/tc-hib/go-winres@v0.3.3 make --in build/windows/winres.json --arch amd64
```

Use `go build` as above: `wails build` embeds its own icon file, which conflicts with this one.

## Project Structure

```text
├── main.go                    # Wails v2 entry point & embedded frontend
├── app.go                     # RPC methods bound to the frontend
├── wails.json                 # Wails configuration
├── internal/
│   ├── model/                 # Shared structs, enums & validation
│   ├── ethcal/                # Gregorian <-> Ethiopian calendar math + tests
│   ├── store/                 # Pure-Go SQLite store, migrations + tests
│   ├── reminder/              # Background due-reminder ticker
│   └── sync/                  # Offline-safe SyncEngine interface & Supabase stub
├── frontend/                  # Vanilla TypeScript + Vite UI
├── supabase/schema.sql        # Mirror Postgres schema + RLS policies
└── .github/workflows/         # Keep-alive & weekly backup workflows
```

## Keyboard Shortcuts

| Key | Action |
| --- | --- |
| `1` | Home |
| `2` | Task List |
| `3` | Today |
| `4` | Calendar |
| `B` | Hide / show sidebar |
| `/` | Search |
| `N` | Focus quick add |
| `C` | Toggle Gregorian / Ethiopian |
| `Esc` | Cancel inline edit / close drawer |
