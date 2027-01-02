# ProA for Android

A small, fast to-do app. It works fully offline, has no ads, no tracking and no account, and shares its data and rules with ProA on the PC.

## What it can do

- Today and All tasks, your own lists, search, and sub-tasks that are always in view.
- Smart typing: `Call Abel tomorrow 3pm`.
- Gregorian and Ethiopian calendar, always with both dates.
- Dates, deadlines, date ranges, notes with lists, priorities, and repeating tasks.
- Reminders that ring again until you answer **Yes, I remember** or **Later**, with your own sound.
- Swipe to finish or delete, with Undo. Hold and drag to change the order.
- Light and dark theme, and backup to a file that the desktop app can read.
- Optional sync with the PC through your own PostgreSQL database.

In a list: tap the **words** of a task to rename it, the **space** beside them to open it, and the **arrow** to show its sub-tasks.

## Install

Download the APK from [Releases](https://github.com/AnamelYilma/Productive_tool/releases) and open it on a phone with Android 8 or newer. Android asks once whether your browser may install apps.

## Sync with the PC

1. Connect ProA on the PC to your database first, as the main README describes.
2. On the phone, open **Settings → Sync with my PC** and paste the same connection string.
3. Tap **Connect**. From then on it syncs by itself: a few seconds after a change, when the internet is back, and now and then in the background.

When both devices changed the same task, both changes are kept. Only when both changed the same field does the later change win.

The connection string holds your database password. ProA keeps it encrypted on the phone and only connects with encryption. Use a database that holds nothing but ProA, and never send the string in a chat.

## Build

PowerShell, in this folder:

```powershell
$env:JAVA_HOME = "C:\Program Files\Microsoft\jdk-17.0.21.103-hotspot"
C:\Android\gradle-8.7\bin\gradle :app:testDebugUnitTest :app:assembleRelease
C:\Android\sdk\platform-tools\adb.exe install-multiple -r app\build\outputs\apk\release\app-release.apk app\build\outputs\apk\release\baselineProfiles\0\app-release.dm
```

- The `.dm` file makes scrolling smooth from the first start (Android 12 or newer).
- `-Pcopy` builds a second app beside the real one, for testing.
- Database check on a phone: install the debug and androidTest APKs, then `adb shell am instrument -w com.anamelyilma.proa.debug.test/com.anamelyilma.proa.DbCheck`.
- **Keep a copy of `proa-release.jks` and `keystore.properties`.** They are not in git. Without them, no update can be installed over the app, and removing the app deletes its tasks.
- The sync tests need an empty PostgreSQL database in `TODO_TEST_POSTGRES`. Its `todo_calendar` tables are removed.

Icons are drawn after [Lucide](https://lucide.dev) (ISC license).
