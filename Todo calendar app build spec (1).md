# Todo calendar app: idea and technology

Dec 30, 2026 · @Anamel

A personal, single-user todo list with a calendar, for Windows and Android. It works fully offline and syncs through Supabase whenever there is internet. The two goals above all others are speed and simplicity.

This page holds only the idea and the technology choices. The details of each feature are discussed with the coding agent when that feature is built.

## Goals

**First goal: build the Windows app.** Android comes after it works well.

1. **Easy to use (the main goal).** Every action, such as adding, editing, moving or finishing a task, is quick, easy and smooth, with as few clicks as possible.
2. **Really useful.** It is made for real use every day.
3. **Light and fast.** The app is small, opens quickly, and uses little memory and processor when running in the background.
4. **Simple, calm design.** The screens stay plain and consistent. No heavy effects, flashy animation or attention-grabbing colours, so it never gets tiring in daily use.
5. **Ready for future features.** Before adding anything, read this whole plan. A new feature must fit the existing ones and keep the app simple and fast.

## Technology

| Part | Choice |
| --- | --- |
| Windows app | Go with Wails |
| Android app | Native Kotlin (most likely), or Flutter |
| Storage on each device | SQLite |
| Server, login and sync | Supabase, free plan |
| Keep the server awake, and back up | GitHub Actions |

Each app saves to its own device first, so it works offline. It syncs when there is internet.

## Feature 1: Todo list

- **Daily, weekly and by day:** see tasks for today, for this week, or for any chosen day.
- **Dates:** when adding a task, choose one of three:
  - a specific day
  - a deadline
  - a range, from one day to another
- **Track:** see what is done, what is left and what is overdue, by day and by week.
- **Good todo list basics:** repeating tasks, reminders, priority, a short note, drag to reorder, and search.

## Feature 2: Calendar

- **Fast add:** click or tap a day, type right there, press Enter. No popup like Notion’s.
- **Everything visible:** the calendar is large and clear enough to add tasks and see all of them in one place.
- **Same tasks as the todo list:** a task added in one shows in the other. A task with a range stretches across its days.
- **Two calendar systems:** a switch between Gregorian and Ethiopian dates.

Both features work the same way on Windows and Android.
