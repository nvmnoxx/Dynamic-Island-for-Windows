# Dynamic Island for Windows

A lightweight, customizable Dynamic Island–style widget for Windows 11. It sits at the top of the screen, as a floating island or as a notch attached to the top edge, and shows your music, notifications, timer, stopwatch, alarms, water reminders, to-do list and weather. You can control all of them right from the island.

![Dynamic Island for Windows](docs/hero.png)

> Not affiliated with Apple. Dynamic Island is a trademark of Apple Inc. This is an independent, free project and is not endorsed by Apple.

One portable `.exe` with no installer and no dependencies. Written in Go with no external libraries.

## Features

**Music**
- Works with any player that shows up in the Windows media controls: Spotify, web browsers and most other players
- Cover art, track title (long titles scroll), artist and a timeline you can drag to seek
- Song lyrics that follow the music, line by line (from [LRCLIB](https://lrclib.net)). Turn them on with the lyrics button next to the music controls; the background takes on the color of the cover art. Click a line to jump to it. The background pulses with the bass of the music. While lyrics are on, the small island stays visible and shows the current line, on the same pulsing background
- The scroll wheel changes the volume of the app that is playing, or the system volume if you prefer

**Notifications**
- Windows notifications appear on the island and stay in a list
- Reply to chats (for example Discord) right from the island, open the app or dismiss
- A new notification that arrives right after another one takes its place at once; the previous one stays in the list
- With Discord's *Exact replies* connected, pictures, GIFs, stickers and server emoji from a message show right in the notification (downloaded only from Discord's servers, kept in memory only; turn it off in **Settings → Discord**). GIFs picked from Discord's GIF search come as video, so the island shows their first frame
- Mute notifications for an hour, until tomorrow or for good, or turn off only the sound
- When you plug in the charger, the island briefly shows *Charging* and the battery level (only on PCs with a battery)

**Water, to-do and weather**
- **Water:** count glasses with one click and see today's total and chart. Reminders are off until you turn them on under **Settings** on the water page: then the island reminds you every hour (you choose the interval), between 8:00 and 22:00, until you reach your daily goal. *In 15 min* snoozes the reminder
- **To-Do:** a short list of today's tasks with a counter. Tasks you check off are removed the next day
- **Weather:** pick your city and see a card with the weather now (temperature, high and low, sunrise and sunset, wind and humidity) next to a grid of the next 7 days or the next hours (switch between **Hours** and **Days**). The **Compact** layout (Settings → Weather) shows only the weather now and the next 4 hours. The data comes from [Open-Meteo](https://open-meteo.com), no account needed
- **Clipboard:** the last 20 texts you copied, in memory only. Off until you turn it on (**Settings → Clipboard**). Click an entry to put it back on the clipboard. Texts that password managers mark as secret are skipped.
- **Calendar:** your calendar from a read-only ICS link (for example the secret iCal address in Google Calendar), with a reminder 10 minutes before. The page shows the day, its events and the whole month; click a day to see its events. The **Compact** layout shows the week and the events of the chosen day. Recurring events and time zones are supported. Off until you add a link (**Settings → Calendar**).
- **Files:** a shelf for files. Drop files on the island and they fall onto the shelf (only their location is remembered). Each file is a tile with a preview made by Windows, like in File Explorer (music files get an icon), its name and size. Click a tile to open the file, or **drag it out of the island** and drop it where you need it: into a folder, an email, or straight into a program such as FL Studio, Premiere or Photoshop, without looking for the file on your disk. Point at a tile to copy the file to the clipboard (paste it with Ctrl+V), show it in Explorer or take it off the shelf. The grid is 1 × 5 by default; set up to 6 rows and 8 columns in **Settings → Files**. Scroll or use the arrows to see more.

**Time zones, habits, calories and performance**
- **Time zones:** clocks of the cities you choose (for example Warsaw, Tokyo, New York), as digital clocks or as dials that turn dark at night, with the day and the hour difference. Add cities in **Settings → Time zones**
- **Habits:** every habit is a card in its own color and icon, with a grid of the last 10 weeks and a **Check in** button. A habit can need more than one check-in a day (for example 3 glasses of water). Tick it by hand, or pin a program to it (for example Blender or FL Studio): after the set number of minutes (15 by default) with that program in front, the day counts by itself. Set a reminder for any habit you haven't done yet that day. Choose the color, icon and times a day in **Settings → Habits**
- **Calories:** your meals for the day at set times. Click a meal to write what the dish is and how many calories it has, tick it when you've eaten, and see the day's total against your goal. Turn on reminders to be told when it's time for the next meal. Set the number of meals and their times in **Settings → Calories**
- **Performance:** the load of the processor, graphics card, memory, disks and network with a chart of the last minute, plus read and write speed, download and upload, video memory, free memory and the free space on each drive
- These pages are hidden at first: turn them on with **Show on the island** in their settings or add them in **Settings → Tabs**

**Timer, stopwatch and alarms**
- Timer on a scrolling ruler: use the scroll wheel or drag it, up to 2 hours, or type the time
- Stopwatch with laps you can scroll through
- Alarms with labels, repeat and snooze

**Look and behavior**
- The expanded island shows the date and time at the top, and the battery level if your PC has a battery. You can hide the clock in **Settings → General**
- Switch pages with **Ctrl + scroll wheel** anywhere on the expanded island, or with the page icons at the bottom. Pages slide sideways, and a long jump flies quickly past the pages in between. In **Settings → Appearance → Navigation** you can choose **Icons**, **Dots** (a line and dots, always visible) or **None** (nothing at the bottom; switch pages with Ctrl + scroll wheel). With more than 9 pages the icons turn into dots
- **Open on expand** (Settings → General): **Active** opens what is happening first, for example the music; **Static** always opens the page you had open last
- **Mini island:** a really tiny island that doesn't expand on hover. Hold Ctrl and click it to expand it
- **Themes:** ready themes (Default, Lime Night, Deep Sea, Nothing, Nothing Light, Space, and the gradients Aurora and Sunset) set the background, accent, font and cover art at once. Save your current look as your own theme, and export your themes to a file to import them on another computer
- **Fonts:** Standard (Segoe UI), **Nothing** (dotted text almost everywhere and a dotted progress bar) or **Space Mono**
- **Shortcuts** (Settings → Shortcuts): choose the key for switching pages with the wheel and for expanding the mini island (Ctrl, Alt or Shift), and set global shortcuts to expand the island, play or pause music, turn on Do not disturb or open settings. A shortcut can be a key combination or a mouse button (the side buttons 4 and 5, or the middle button with Ctrl, Alt or Win). With a shortcut for expanding the island set, you can turn on **Only the shortcut shows the island**: the island then ignores the mouse until you press the shortcut, so it never opens by accident and clicks go through it to the window below. The program doesn't track your keyboard: Windows reports only the combinations you set
- Island or Notch style: float just below the top edge of the screen, or hang from it like a notch with curved corners
- Background and accent colors, a gradient background (vertical, horizontal or diagonal), opacity, background blur, corners (up to 200% for an extra round island), size, position and edge gap
- Always visible, visible only while something is active, or fully hidden until you point at the top edge
- English and Polish
- **Settings window:** all options in one window with a sidebar (the program's settings under *App*, the settings of each page under *Tabs*), search and its own title bar. Open it from the right-click menu (*Settings…*) or with the window button next to the settings tabs on the island. In **Tabs**, every page is a tile with a small preview: drag tiles between *On* and *Available*, and within *On* to change the order. The settings on the island stay as they are
- A welcome screen shows what's new the first time a new version starts

**Updates**
- Checks GitHub for a new version and tells you on the island. One click downloads it, replaces the program file and restarts
- If an antivirus or OneDrive holds the file for a moment, it waits and tries again. If the `.exe` is in a folder like Program Files, Windows asks for administrator permission first
- Check by hand in **Settings → Updates**, or let it install new versions by itself

![Themes](docs/themes.png)

![Notch style](docs/notch.png)

![Lyrics](docs/lyrics.png)

![Weather, to-do and water](docs/pages.png)

![Water reminder and charger](docs/alerts.png)

![Settings window and welcome screen](docs/settings.png)

![Calendar, files, Discord pictures, the Nothing font and a gradient theme](docs/new.png)

![Time zones, habits, calories and performance](docs/more.png)

## Download

1. Open [Releases](../../releases) and download `Dynamic Island.exe`.
2. Put it in any folder and run it.

The program is not code-signed, so Windows SmartScreen may say *Windows protected your PC*. Click **More info → Run anyway**.

Requirements: Windows 11, 64-bit.

## How to use

- **Click** the island to expand it, **right-click** for the menu.
- **Scroll** over the music timeline to change the volume, over the timer ruler or time to set minutes, over the laps or a long list to see more. Elsewhere the wheel does nothing, so you can't change anything by accident.
- **Switch pages** with **Ctrl + scroll wheel**: hold Ctrl and turn the wheel anywhere on the expanded island to go to the next or previous page, quickly and without aiming at small buttons. It never touches the volume, timer or lists. You can also click the icons or dots at the bottom. You can pick Alt or Shift instead of Ctrl in **Settings → Shortcuts**.
- **Mini island:** with the mini island on, hold **Ctrl and click** the island to expand it.
- **Settings** are under the last icon, or in their own window: right-click the island and choose **Settings…**. There you can also turn on *Start with Windows*. In the window, type in the search box to find any option.
- **Pages:** at first the island shows Music, Timer, Stopwatch, Alarm, To-Do and Notifications. Water, Weather, Clipboard, Calendar, Files, Time zones, Habits, Calories and Performance are there too: add them and choose their order by dragging tiles in **Settings → Tabs** (in the settings window). Clipboard, Calendar and Files also appear when you turn them on or drop a file; Time zones and Habits when you add a city or a habit.
- **Files:** drag a tile out of the island and drop it in a folder or a program to put the file there.
- **Calories:** click the dish or the calories next to a meal, type, and press Enter. Click the circle when you've eaten.
- **Weather:** on the weather page, click the city name and type a city, then press Enter and pick it from the list.
- **Lyrics:** on the music page, click the speech bubble left of the controls. The island widens and shows the words of the song as it plays, and the small island shows the current line instead of the cover and title. Click the bubble again to hide them.
- To switch between the island and the notch, open **Settings → Appearance → Style**.

When a new version is out, the island shows a notification. Click **Update**: it downloads the new version from GitHub, checks that the file is complete, replaces its own `.exe` and starts again. Your settings stay. In **Settings → Updates** you can check by hand, turn on *Install updates automatically*, or turn off *Check for updates automatically*.

If the `.exe` is in a folder that needs administrator rights, such as Program Files, Windows asks for permission when you click **Update**. Automatic updates never ask by themselves: they show the notification instead. If your antivirus blocks the new version, the island tells you, and you can download it from GitHub by hand.

You can also update by hand: quit from the right-click menu, replace the `.exe` and start it again.

To remove it, turn off *Start with Windows*, quit the program, then delete the `.exe` and the `%APPDATA%\Dynamic Island` folder.

## Exact Discord replies (optional)

Without this, replies are typed into the Discord window. If the program can't confirm that the right chat is open, it never sends the message by itself. To make every reply go exactly where the person wrote to you, on any server or in a private chat, connect Discord in **Settings → Discord**:

1. In the [Discord Developer Portal](https://discord.com/developers/applications), click **New Application**.
2. Open **OAuth2** and add the redirect `http://localhost`.
3. Paste the **Application ID** and **Client Secret** into the island and click **Connect**.

Treat the Client Secret like a password and don't share it with anyone. The island stores it encrypted by Windows and only on your PC.

## Privacy

- Everything stays on your PC. Settings are in `%APPDATA%\Dynamic Island`.
- The program connects to GitHub to look for a new version (at start and every 6 hours) and to download it. It sends nothing about you. You can turn this off in **Settings → Updates**.
- With lyrics turned on, the program asks [LRCLIB](https://lrclib.net) for the words of the song that is playing. It sends only the title, artist and length of the song, and only while lyrics are on.
- To make the lyrics background pulse with the bass, the program listens to the sound your PC plays (around 125 Hz), only while lyrics are shown (on the music page or the small island) and music is playing. The sound is only measured on your PC; it is never recorded, saved or sent.
- With a city set, the weather page asks [Open-Meteo](https://open-meteo.com) for the weather. When you search for a city, the name you type is sent; after that only the city's coordinates are sent, and only while the weather page is open. No account and no key are needed.
- Water reminders, the to-do list, habits and meals stay on your PC.
- Time zones: when you search for a city, the name you type is sent to [Open-Meteo](https://open-meteo.com), which gives back its time zone. The clocks themselves are counted on your PC.
- Habits with a pinned program: once a second the program checks which program is in front, by its file name only (for example `blender.exe`), and only while some habit has a program pinned. Only the minutes of the pinned habit are saved. Time stops counting after 10 minutes without mouse or keyboard. Nothing is sent anywhere.
- The performance page reads the load of your PC from Windows' own counters, only while the page is open. Nothing is saved or sent.
- Dragging a file out of the island uses Windows' own drag and drop: the file stays where it is, and the program you drop it on decides whether to copy or link it.
- The clipboard history stays in memory and is never written to disk or to the log. With a calendar link set, the program downloads that one address every 15 minutes (read-only). The link is saved in your settings file and is never shown or logged, so keep it private. The files shelf remembers only file locations. The previews of the files are made by Windows on your PC, the same way File Explorer makes them, and are kept in memory only.
- The only other connection is to Discord, and only if you connect it. With Exact replies connected, pictures, GIFs and emoji from messages shown on the island are downloaded from Discord's own servers (cdn.discordapp.com and *.discordapp.net), kept in memory only and never logged. Turn this off in **Settings → Discord**.
- Global shortcuts use Windows' own hotkey system: the program is told only about the combinations you set and never reads other keys. With a mouse button set as a shortcut, the program asks Windows for mouse input and looks only at which buttons are pressed; mouse movement is not read, and nothing is saved or sent.
- Theme files you export contain only theme names, colors and the font.
- The log file (`log.txt`) never contains message text.
- With background blur on, the island doesn't appear in screenshots, recordings or screen sharing. Windows has to leave it out so the island can see what is behind itself.

## Building from source

You need [Go](https://go.dev/dl/) 1.24 or newer.

On Windows (PowerShell):

```powershell
$env:CGO_ENABLED = "0"
go build -trimpath -ldflags "-s -w -H windowsgui" -o "Dynamic Island.exe" ./cmd/dynamic-island
```

On Linux or macOS:

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o "Dynamic Island.exe" ./cmd/dynamic-island
```

Tests and screenshots run on Linux or macOS, without Windows:

```sh
go test ./...
(cd internal/widget && go run ../../cmd/dynamic-island preview)  # renders every view as PNG into ./preview
(cd internal/widget && go run ../../cmd/dynamic-island preview 1.5 pl)  # in Polish
```

Notes for developers:
- `internal/winapi/vt_windows.go` holds COM vtable indices and interface IDs. It is generated by `tools/gen_vt.py` (run it from `internal/winapi`) from the [windows-rs](https://github.com/microsoft/windows-rs) metadata.
- The icon and manifest are compiled into `rsrc_windows_amd64.syso` from `wyspa.rc`. If you change them, rebuild it, for example with `windres wyspa.rc -O coff -o rsrc_windows_amd64.syso`, or `llvm-rc /FO wyspa.res wyspa.rc` and `llvm-cvtres /MACHINE:X64 /OUT:rsrc_windows_amd64.syso wyspa.res`.
- Updates come from the latest GitHub release. For each release, raise `App` in `internal/version/version.go` and the versions in `wyspa.rc` and `wyspa.manifest`, tag the release `v` + `appVersion` (for example `v1.2`) and attach the `.exe`. If the tag is newer than the version inside the `.exe`, the program keeps offering the same update.
- Code comments are in Polish.

## Author

Dynamic Island for Windows is created by **noxxy**. It was built with the help of [Claude](https://claude.ai), an AI assistant by Anthropic.

## License

See [LICENSE](LICENSE). The fonts in `internal/widget/prevfonts` have their own licenses, listed in [internal/widget/prevfonts/README.md](internal/widget/prevfonts/README.md). The fonts built into the program (Space Mono and Doto, for the *Space Mono* and *Nothing* styles) are under the SIL Open Font License 1.1, listed in [internal/gfx/fonts/README.md](internal/gfx/fonts/README.md).
