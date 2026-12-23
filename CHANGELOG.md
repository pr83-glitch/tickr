# Changelog

## 0.4.3 — 2026-12-23

Bug fixes.

**Settings and data**
- Uninstalling with “delete settings” also puts your custom fonts in the safety copy, and says
  that they are in the settings folder. Nothing is deleted if a file cannot be copied.
- Two open Tickr windows no longer undo each other's settings or today's Pomodoro count.
- City search results that arrive while the theme menu or font gallery is open wait until it is
  closed. Before, later theme, colour or font changes could silently not be saved.
- If a custom font is missing, the default is shown but your choice is kept for when it returns.
- A `config.toml` that is a symlink (dotfiles) stays a symlink when settings are saved.
- A settings file that cannot be read is no longer overwritten with defaults.

**System timer**
- The confirmation shows the time in your clock's format (2:14 PM or 14:14).
- The first click on Cancel works even while a finished timer is flashing.
- The Start button is always visible, also in very short windows.
- The end time in the top bar is right after the computer was suspended.

**Font gallery**
- Tiles are bigger and samples shrink to fit, so the fonts are shown instead of plain text.

**Install and downloads**
- Windows: `tickr.exe --install` keeps the `.exe` ending, and uninstall works while Tickr is the
  program being removed (not yet tested on a real Windows computer).
- `tickr --update` also finds macOS and Windows releases.
- The downloads include the licences of the built-in fonts (`FONT_LICENSES.txt`).
- Tickr can be built for 32-bit computers.

## 0.4.2 — 2026-12-22

- All downloads now share one name format: `tickr-<version>-<system>-<chip>`, for example
  `tickr-0.4.2-windows-x64.zip`. They are all packed, with the program simply called `tickr`
  (`tickr.exe` on Windows) and the documents included.
- `tickr --update` finds releases named `x64` as well as the older `amd64` ones.
- `make release` builds the Linux, macOS and Windows downloads in one go.
- Building with `make` works when the project folder has a space in its path.

## 0.4.1 — 2026-12-22

- Tabs are now switched with **Alt+1–4** instead of 1–4 (`[` / `]` still work). The top bar shows
  the keys on windows at least 100 columns wide.
- System: **1 Log out · 2 Suspend · 3 Reboot · 4 Shutdown** choose the action (5 Hibernate, where
  supported). Lock is removed.
- System: `+` / `-`, the buttons and the mouse wheel change the time by 5 minutes.
- System: “Arm” is now called “Start”.
- System: the Action row is hidden while an action is started and returns when it is cancelled.

## 0.4.0 — 2026-12-15

Full UI rework, world map background, theme picker popup, and minimal Zen mode.

**Everywhere**
- New clean top bar (`◷ tickr` left, mode tabs centered) with a hairline divider and accent indicator so running timers no longer shift the bar.
- New tab order: **1 Clock · 2 System · 3 Pomodoro · 4 Timer**.
- **Backgrounds:** scalable terminal backdrops (**World map**, **Mountains**, **Waves**, **Topography**, **Starfield**, **Dot grid**, or **Off**). Defaults to World map in a dimmer clock colour so digits stay crisp, clips cleanly behind the top and bottom bars so Zen mode never stretches the background, and toggles on/off with `b`.
- **Cross-platform support:** native power commands, chime playback, and desktop notifications for **Linux**, **macOS**, and **Windows**.
- Minimal **Zen mode (`z`)** across all tabs: on System, Pomodoro, and Timer it hides controls, presets, and progress bars, leaving only the top status line and big digits. Entering Zen closes Customize; opening Customize leaves Zen.
- Symmetrical bottom hairline + clickable contextual key bar (including `z zen`, `c customize`, `? help`, `q quit` and all screen actions), modal background dimming for dialogs/help/warnings, dynamic terminal window title, `Ctrl+Z` suspend/resume, `NO_COLOR`/`--no-color` TUI support, and a clean non-TTY guard.

**Tabs & Controls**
- Clock: refined AM/PM badge, subtle editorial divider above date/week, and emphasized weather temperature.
- System: hero-first layout (status + big countdown above Action/When controls), dimmed controls while armed, action-specific Arm/Cancel button, and 60-second warning overlay with a live progress track.
- Pomodoro: segmented phase header, next-phase preview, `%` progress track, and `−1m`/`+1m` buttons.
- Timer: semantic status strip (`READY` / `RUNNING` / `PAUSED` / `DONE`), monochrome-safe progress track (`━` vs `─`) with `%`, and quieted presets while running.

**Customize, Themes & Help**
- Borderless split-studio Customize layout on wide terminals (`>= 96` cols) with horizontal section tabs and live preview (including world map); stacked layout on narrower screens.
- **Theme picker popup menu:** pressing Enter (or clicking) on Theme opens a searchable floating list of all 15 themes with live preview as you move through them, Enter to keep, Esc or outside click to cancel.
- Fixed Font Gallery active tab text contrast on the System theme.
- Upgraded text inputs with full cursor editing (`←`/`→`/`Home`/`End`/`Delete`/`Ctrl+K`), titled modal dialogs, and a fixed-width Help popup (2-column cheat sheet on wide terminals).

## 0.3.1 — 2026-11-12

- **Custom fonts:** `.ttf` / `.otf` files in `~/.config/tickr/fonts/` (or `TICKR_FONTS_DIR`)
  can be used for the clock. Pixel fonts are drawn on their own pixel grid, so they stay
  crisp; fonts without `:` get one drawn for them.
- Font gallery: built-in and custom fonts are on separate tabs (`Tab` or click to switch).
- Header tabs and the bottom key bar are centred.
- Customize: the settings sit in a rounded card, like the preview next to them.
- `tickr --list-fonts` marks custom fonts.

## 0.3.0 — 2026-11-12

New look for the whole interface.

**Everywhere**
- New header: the active tab is underlined in the accent colour, tab numbers are shown,
  and a running timer, pomodoro or armed system action shows its time next to its tab
  (e.g. `Timer ● 8:31`), so you can see it from any tab.
- Buttons are filled "pills" instead of `[ brackets ]`; the main action stands out.
- The key bar shows this screen's keys on the left and zen / customize / help / quit on
  the right. One line less of chrome, so the clock gets more room.

**Clock and time**
- 12-hour time is now the default for new settings.
- New *Leading zero* setting: `09:05` or `9:05` (also `05:00` / `5:00` on timers).
- Small times ("Ends at", System "At") follow the 12/24-hour setting.
- System "At" accepts `11:30 pm`, `11pm` and `7a` as well as `23:30`.
- The day is bold and the week number dimmed in the line under the clock.

**Customize**
- Settings are split into sections (Style, Shape, Clock, Weather, Pomodoro, Alerts) with
  a clickable sidebar; `Tab` / `Shift+Tab` switch sections. A help line explains the
  selected setting. The preview moves above the settings unless the window is very wide.
- New font gallery instead of cycling fonts with ← →: every font as a sample tile, a
  full-size preview of the selected one, type-to-search, arrows to move, Enter to use.

**Tabs**
- Timer: progress bar, status, presets and controls tightened up; ±1m buttons.
- Pomodoro: phase title (FOCUS / SHORT BREAK / LONG BREAK) and round dots `● ◉ ○ ○`.
- System: Arm and Cancel only show when they can be used; "● Armed" status.

## 0.2.0 — 2026-11-12

Fixes from a four-model code review.

**System timer safety**
- The last-minute warning is now always on top. Dialogs and help close when it starts,
  Esc / c / Enter / Space / q always cancel, and a tiny window still shows it with a
  Cancel button.
- Waking the computer during the warning restarts the full 60 seconds instead of acting
  at once.
- Scrolling over the In/At buttons no longer changes the mode while armed.

**Timers and suspend**
- Timers pause while the computer is suspended (now documented). "Ends at" and the
  System status line show the real end time after waking.
- After waking, the clock catches up within 10 seconds and the weather refreshes.
- Pomodoro `+` / `-` now work on a stopped phase (at least 1 minute).
- Typing a huge number (e.g. 307445735) is rejected instead of wrapping to a short time.

**Customize and keys**
- Switching Weather → Location to Auto keeps your hand-picked city for later.
- A font you only preview is never saved; `R` does nothing while a list is open.
- Long coloured values are cut safely on narrow windows.
- Ctrl+C twice quits; `q` works while a list is open; Esc leaves zen in one press.
- The help screen wraps to fit narrow windows; buttons wrap onto a second row instead
  of being cut off, and hidden buttons cannot get keyboard focus.

**Install, update, uninstall**
- `--uninstall --bin-dir DIR` removes that copy, even when the install record points
  elsewhere. A file that does not answer `tickr --version` is never deleted. A stale
  install record is cleared.
- `--update` without an install record installs to `~/.local/bin`.
- The installer writes through a new, uniquely named temporary file.
- Release clean-up only removes exact release names.
- "Delete settings" says that it also removes backups of old versions.

**Reliability and speed**
- A damaged settings file never overwrites an older `.bad` copy; a damaged state file is
  kept as `state.json.bad`.
- Without `XDG_RUNTIME_DIR` the chime goes to a private temporary folder.
- The hibernate check at start-up gives up after 2 seconds.
- The terminal bell goes through Bubble Tea, so it cannot garble the screen.
- A weather reply for a city you just changed away from is ignored.
- Settings are written once you stop scrolling, not on every wheel step.
- Idle Timer/Pomodoro screens redraw less often; the timezone is read every 10 minutes.
- "updated 1 day ago" (was "1 days ago"). Unused code removed.

## 0.1.0 — 2026-11-11

First version.

- Big pixel-font clock (125 fonts from bit's ansifonts) with fixed-width digits, gradient,
  shadow, size 0.5×–4× and automatic shrink-to-fit.
- Day, date (5 formats), ISO week number and weather lines, each toggleable.
- Weather from Open-Meteo in °C; city from the system timezone by default, or searched.
- Timer with presets, typed times, mouse-wheel digits, progress bar, finish flash,
  sound and notification.
- Pomodoro with focus/short/long phases, round counter, auto-start options and a
  "done today" count that resets at midnight.
- System timer (shutdown, reboot, suspend, hibernate, lock, log out) “in N minutes” or
  “at HH:MM”, with confirmation, a 60-second warning overlay and quit protection.
  `--fake-power` for safe testing.
- 15 themes: System (default, uses the terminal's own colours), Catppuccin Mocha,
  Macchiato and Latte, Tokyo Night and Storm, Nord, Dracula, Gruvbox Dark and Light,
  Solarized Dark, One Dark, Rosé Pine, Kanagawa and Everforest.
- Customize panel with live preview, font picker with search, colour palette (terminal
  colours + fixed colours), #hex or ansi:N, and random style. Settings auto-save.
- `tickr --install` / `--uninstall` / `--update` (+ `install.sh` and `uninstall.sh` in
  each release): asks first, backs up replaced versions, never uses sudo or edits shell
  config. Releases now go to `Release/` inside the project as a folder and a tarball.
- Zen mode, help screen and key bar generated from one key table; every action works by
  mouse and keyboard.
