# Todo Calendar

**A fast, light, offline-first calendar and to-do list for Windows — built with Go, with the Ethiopian calendar built in.**

Todo Calendar puts your tasks, calendar, and sub-tasks together in one calm desktop app. It opens quickly, works without an internet connection, keeps your data on your own computer, and is free to use.

---

## Why I Built This

I built my own Todo Calendar because I wanted one place for my days: a calendar and a to-do list together, with sub-tasks.

I know what you may be thinking — every beginner starts coding with a calendar or a to-do app. I understand that. But this is not a practice project. I built it to use every day, for real.

I use Notion for notes only. For daily tasks, I tried other to-do apps, but they were missing features I needed, and none of them felt right for me. I am always fighting with myself to stay productive, so I wanted a tool that feels comfortable — one I can shape, change, and improve until it works exactly the way I want.

That is why I built it as a desktop app in Go. It is very fast, easy to use, and lightweight. It also shows the Ethiopian calendar, because that is how I think about my days.

The Android version, written in Kotlin, is ready too — fast, small, and easy to use. See [ProA for Android](android/README.md).

## The Goals

| Goal | What it means in the app |
| --- | --- |
| **Easy to use** | Add, edit, move, or finish a task in a few clicks or one keystroke. |
| **Really useful** | Built for everyday use, not as a demo. |
| **Light and fast** | One small `.exe`, quick to open, and stays out of the way. |
| **Calm design** | Clear light and dark themes, strong contrast, and only short, gentle animations. |
| **Free and yours** | No subscription, no paid service, no account needed, and your data stays on your computer. |
| **Ready to grow** | A simple structure that leaves room for syncing and the Android app without making the desktop app heavy. |

## What It Can Do Today

### Home: calendar and task list in one place

- The app opens on **Home**: a full month calendar with a task panel beside it.
- The **Today** and **All Tasks** buttons at the top right switch what the panel shows. Click the active button again to close the panel and give the calendar the whole window.
- **All Tasks** shows every task in one plain list, dated or not. Its quick-add box can add a task with **No date** or for **Today**.
- Drag any task from the panel onto a calendar day to schedule it.

### Task List, Today, and My Lists

- **Task List** shows every task, with or without a date. Sort it by **My order**, **Date**, **Priority**, or **Name**. An **Overdue** button appears whenever something is late.
- **Today** shows only today's tasks.
- **My Lists**: create your own lists (for example, Work or Family) from the sidebar, then choose a list when you add or edit a task. Click a list's title to rename it; deleting a list keeps its tasks.
- Each task belongs to one list for now. A task in a list still appears on its date in the calendar.
- Search is at the bottom of the sidebar.

### Calendar

- **Fast add:** click an empty space in any day, type the task, and press `Enter`. No popup window.
- **Move a task:** drag a task to another day.
- **Connect days into a range:** drag the handle on the right edge of a task across several days to turn it into one continuous bar.
- **Resize days:** drag the small line beside a weekday name to make that day wider or narrower.
- **Calendar size:** **−** and **+** make the boxes and text smaller or bigger together. **Fit** puts the whole month back in the window.
- Multi-day and range tasks stretch across their days in each week row.
- Switch between **Gregorian** and **Ethiopian** calendars at any time. Both directions are calculated correctly, including Pagume 5/6 and leap years.

### Tasks and sub-tasks

- Three date types: **Specific day**, **Deadline**, and **Range** (start to end).
- Priority (**Low**, **Medium**, **High**), a short note, and drag-to-reorder in the task list.
- **Sub-tasks** inside any task: expand a task or open it to add, check, rename, or delete sub-tasks. A small progress bar shows how many are done.
- **Repeating tasks:** daily, weekly, monthly, or yearly. The next task keeps its range length, the reminder moves with the task, and sub-tasks come back fresh (unchecked). A monthly repeat returns to its original day (for example, the 31st) after shorter months.
- **Reminders** appear as a Windows notification and a banner inside the app. The app must be open or minimized; reminders missed while it was closed appear the next time you open it.
- **Smart typing:** type `Call Abel tomorrow 3pm` and the date and reminder are filled in. It also reads days (`friday`), dates (`Jan 5`), and `in 2 weeks`. Click the hint under the box to keep the text as it is.
- **Finished tasks** are folded away under the list. They are **deleted permanently 7 days** after you finish them.
- **Undo** appears for 8 seconds after you delete a task or sub-task.
- **Done / Left / Overdue** counts for today.

### Look, feel, and backup

- **Light / Dark / System** themes. Both use clearly separated surfaces and visible borders, so every cell and button is easy to tell apart. The dark theme is comfortable in low light.
- Short, smooth animations (about 0.2 seconds) for tasks, pages, and panels. They respect the Windows "Animation effects" setting.
- **Export a JSON backup** of all tasks, lists, and settings from Settings, and **restore** from it. Restoring adds back missing tasks and lists; it does not change tasks you have now, and it does not restore settings.
- Drag the right edge of the sidebar to make it wider or narrower; double-click the edge to reset it. Hide or show it with the panel button or `B`. The app remembers your choice.

### Keyboard shortcuts

| Key | Action |
| --- | --- |
| `1` | Home |
| `2` | Task List |
| `3` | Today |
| `4` | Calendar |
| `B` | Hide / show sidebar |
| `/` | Search |
| `N` | Quick add (in Calendar, focuses today's cell or the panel add box) |
| `Tab` | In the add box: open Details and go to the date (`Esc` goes back) |
| `C` | Switch Gregorian / Ethiopian |
| `Delete` | Delete the open or focused task (not while typing in a field) |
| Right-click | Open the details of a task |
| `Esc` | Cancel an edit or close the task panel |

## Try It in One Minute

1. Open the app. You land on **Home**, with the calendar and today's task list side by side.
2. Click an empty space inside a day, type `Buy milk`, and press `Enter`.
3. Click the task to open its panel: set a deadline, priority, repeat, reminder, note, list, or sub-tasks.
4. Use the **Today** and **All Tasks** buttons to change the side panel, then drag a task onto another day.
5. Press `4` for a full-width calendar, `C` to switch to the Ethiopian calendar, and `B` to hide the sidebar.
6. Open **Settings** to change the theme, week start, or default calendar, and to export a backup.

## Built With

| Part | Choice | Why |
| --- | --- | --- |
| Desktop app | **Go + Wails v2** | One small native Windows `.exe`; the window uses the WebView2 runtime already present on Windows 10 and 11. |
| Interface | **TypeScript + Vite** | Lightweight and framework-free, so it loads fast and is easy to change. |
| Local storage | **SQLite** (`modernc.org/sqlite`, pure Go) | A reliable single-file database with no C compiler and no external server. |
| Ethiopian calendar | Custom Go + TypeScript conversion | Correct handling of leap years and Pagume; tested across many years. |
| Optional sync in ProA (Gio) | **PostgreSQL** | Connect your own database, including Supabase Free. The Wails version still works offline only. |
| Android app | **Kotlin + Jetpack Compose** | Fast, small (1.3 MB), and native, matching the goals of the desktop app. |

## Build and Run

### Requirements

- Windows 10 or 11 with the **WebView2 Runtime** (already installed on most PCs)
- **Go 1.26 or newer** (no C compiler needed)
- **Node.js 18 or newer** with npm

### Steps (PowerShell)

```powershell
git clone https://github.com/AnamelYilma/Productive_tool.git
cd Productive_tool

# 1. Build the interface
cd frontend
npm install
npm run build
cd ..

# 2. Build the desktop app
go build -tags "desktop,production" -ldflags "-w -s -H windowsgui" -buildvcs=false -o build\bin\TodoCalendar.exe .

# 3. Open it
.\build\bin\TodoCalendar.exe
```

The first launch can take a few seconds while WebView2 starts. After that, the window appears almost at once.

### Tests

```powershell
go test -count=1 ./internal/...
go vet ./...
cd frontend; npm test; cd ..   # needs Node.js 22.18 or newer
```

### Optional: Wails CLI for live development

```powershell
go install github.com/wailsapp/wails/v2/cmd/wails@latest
wails dev
```

The `go build` command above is the recommended way to build the app. `wails build` embeds its own icon file, which conflicts with the custom icon in `build/windows/icon.ico`. After changing the icon, regenerate the resource with:

```powershell
go run github.com/tc-hib/go-winres@v0.3.3 make --in build/windows/winres.json --arch amd64
```

## Your Data

- Everything is stored on your computer in one SQLite file: `%APPDATA%\TodoCalendar\data.db`.
- The app creates the database on first launch and upgrades it automatically when a new version needs it. Your existing tasks are kept.
- Nothing is sent anywhere. No account, no tracking, and no internet connection is required.
- **Backup:** go to **Settings → Local Storage & Backup → Export JSON Backup**.
- Removing the `.exe` does not remove your data. To delete everything, remove the `%APPDATA%\TodoCalendar` folder.

## Project Structure

```text
├── main.go                  # Wails entry point; embeds the built interface
├── app.go                   # Functions the interface calls (tasks, lists, calendar, backup, sync)
├── internal/
│   ├── model/               # Task, list, subtask, and settings types + validation
│   ├── ethcal/              # Gregorian <-> Ethiopian calendar conversion + tests
│   ├── store/               # SQLite storage, migrations, repeat logic + tests
│   ├── reminder/            # Background reminder check (every 30 seconds)
│   └── sync/                # Sync interface + offline Supabase placeholder
├── frontend/                # TypeScript + Vite interface (no runtime framework)
├── android/                 # ProA for Android (Kotlin)
├── supabase/schema.sql      # Postgres schema + row-level security for future sync
├── .github/workflows/       # Supabase keep-alive + weekly backup workflows
└── build/windows/           # App icon resource files
```

## ProA desktop sync (Gio)

Open **Settings → Sync with your own database** in ProA. You need a PostgreSQL connection string. If you use Supabase Free, follow these steps.

1. In your Supabase project, open **Connect → Direct**. Under **Connection Method**, select **Session pooler**.
2. Copy the entire connection string. Look for `.pooler.supabase.com` and port `5432`. Your project ID and host will differ from this example.

   ```text
   postgresql://postgres.abcdefghijklmnopqrst:[YOUR-DATABASE-PASSWORD]@aws-0-us-east-1.pooler.supabase.com:5432/postgres
   ```

3. In your own string, replace only `[YOUR-DATABASE-PASSWORD]`, including the brackets, with your database password. URL-encode special characters in the password (for example, `@` becomes `%40`). Keep the username, host and port exactly as copied.
4. Paste the full URL into ProA. Click **Connect**, then **Create tables** if prompted. A **Last synced** time confirms the first sync succeeded. Use the same database on each device.

The direct host normally requires IPv6. The Session pooler accepts IPv4 and assigns one database connection for the duration of each client session. Its username includes the project reference. Changing only the host can cause a login error.

### Optional GitHub keep-alive for one project

This workflow checks only the database configured by the repository owner. Desktop users never need to send their connection strings to the maintainer.

1. In your own repository, open **Settings → Secrets and variables → Actions → New repository secret**. Set `SUPABASE_KEEPALIVE_URL` to the complete Session pooler URI. Prefer a dedicated login with only permission to connect. The check needs no access to task tables.
2. With the workflow on the default branch, open **Actions → Supabase Keep-Alive → Run workflow**. Check that the query returns 1.
3. The workflow runs `SELECT 1` every eight hours. This can reduce [inactivity pauses](https://supabase.com/docs/guides/platform/free-project-pausing) but cannot guarantee uptime. Restore an already paused project from the Supabase dashboard.

## Status and Roadmap

**Working now (Windows v0.1):** calendar and task home, task list, today, custom lists, sub-tasks, repeating tasks, reminders, smart typing, Gregorian and Ethiopian calendars, drag to move and connect days, backup export and restore, light and dark themes, and keyboard shortcuts.

**Planned next:**

1. **Wails cloud sync:** the Wails app still reports setup pending. ProA (Gio) supports PostgreSQL sync today.
2. Everyday refinements.

The rule for every new feature stays the same: it must be genuinely useful and must not make the app slower, heavier, or harder to understand.

## Feedback

This is a personal project, but ideas and bug reports are welcome. Open an issue on [GitHub](https://github.com/AnamelYilma/Productive_tool/issues).
