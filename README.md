# Tickr

A clean, customizable clock that lives right inside your terminal window. Alongside the big pixel-art clock, it comes with a countdown timer, a Pomodoro focus timer, scheduled power actions (shut down, restart, sleep, or log out), live weather, and subtle backgrounds like a world map or mountain range.

Works on **Linux**, **macOS**, and **Windows** — you can use your keyboard, your mouse, or both.

## Preview

<table>
  <tr>
    <td colspan="2" align="center">
      <img src="docs/images/clock.png" alt="Tickr showing a big clock with the date and weather over a world map"><br>
      <b>Clock</b><br>Time, date, and local weather over a world map
    </td>
  </tr>
  <tr>
    <td width="50%" align="center" valign="top">
      <img src="docs/images/system.png" alt="System tab"><br>
      <b>System</b><br>Schedule a shutdown, reboot, suspend, or log out
    </td>
    <td width="50%" align="center" valign="top">
      <img src="docs/images/pomodoro.png" alt="Pomodoro tab"><br>
      <b>Pomodoro</b><br>Focus sessions and breaks
    </td>
  </tr>
  <tr>
    <td width="50%" align="center" valign="top">
      <img src="docs/images/timer.png" alt="Timer tab"><br>
      <b>Timer</b><br>A simple countdown
    </td>
    <td width="50%" align="center" valign="top">
      <img src="docs/images/zen.png" alt="Zen mode"><br>
      <b>Zen mode</b><br>Just the clock, nothing else
    </td>
  </tr>
  <tr>
    <td width="50%" align="center" valign="top">
      <img src="docs/images/customize.png" alt="Customize screen"><br>
      <b>Customize</b><br>Change the look with a live preview
    </td>
    <td width="50%" align="center" valign="top">
      <img src="docs/images/fonts.png" alt="Font gallery"><br>
      <b>Font gallery</b><br>125 built-in pixel fonts
    </td>
  </tr>
</table>

*These pictures show different built-in themes and backgrounds. When you first open Tickr, it uses your terminal's own colors, and you can change the look any time by pressing `c`.*

---

## Download & Run

Go to the [**Releases** page](https://github.com/pr83-glitch/tickr/releases/latest) and download the file for your computer:

| Your computer | File to download |
|---|---|
| **Windows** (64-bit) | `tickr-0.4.3-windows-x64.zip` |
| **macOS** (Apple Silicon — M1 or newer) | `tickr-0.4.3-macos-arm64.tar.gz` |
| **macOS** (older Intel Macs) | `tickr-0.4.3-macos-x64.tar.gz` |
| **Linux** (64-bit Intel or AMD) | `tickr-0.4.3-linux-x64.tar.gz` |

*(`x64` means a regular 64-bit Intel or AMD computer.)*

### Windows

1. Right-click the downloaded `.zip` file and choose **Extract All**.
2. Open the extracted folder until you see `tickr.exe`. Right-click an empty spot and choose **Open in Terminal**. (**Windows Terminal** is recommended — it displays the colors, icons, and backgrounds properly.)
3. Start it:
   ```powershell
   .\tickr.exe
   ```
4. *(Optional)* If you want to open it by just typing `tickr` from any folder, move `tickr.exe` into a folder that Windows checks for commands (such as `%LOCALAPPDATA%\Microsoft\WindowsApps`).

### macOS

1. Open the **Terminal** app, then unpack the file and start Tickr (on an Intel Mac, replace `arm64` with `x64`):
   ```sh
   cd ~/Downloads
   tar -xzf tickr-0.4.3-macos-arm64.tar.gz
   cd tickr-0.4.3-macos-arm64
   ./tickr
   ```
   If your browser already unpacked the download, skip the `tar` line.
2. **If macOS blocks the app** ("cannot be opened because the developer cannot be verified"), run this once to clear macOS's download block, then launch it again:
   ```sh
   xattr -d com.apple.quarantine tickr
   ./tickr
   ```
3. *(Optional)* To install it so you can type `tickr` from anywhere:
   ```sh
   ./tickr --install
   ```

### Linux

```sh
tar -xzf tickr-0.4.3-linux-x64.tar.gz
cd tickr-0.4.3-linux-x64
./tickr          # run it right away
./install.sh     # or install it to ~/.local/bin (asks before doing anything)
```

---

## What you can do with it

### Switch between 4 tabs
Click a tab at the top, or press **`Alt+1`**, **`Alt+2`**, **`Alt+3`**, or **`Alt+4`** on your keyboard:

1. **Clock** — Large pixel-font clock with optional seconds, weekday, date, week number, and local weather.
2. **System** — Schedule your computer to log out (`1`), suspend (`2`), reboot (`3`), shut down (`4`), or hibernate (`5`, where supported) either after a set number of minutes or at a specific time (like `11:30 pm`).
   - *Safety built in:* It always asks before starting, closing Tickr cancels the timer, and in the final 60 seconds a full-screen warning appears so you can cancel with one click or by pressing `Esc`.
3. **Pomodoro** — Guided focus and break sessions (25 min focus, 5 min short break, 15 min long break by default — all editable) with round dots and a daily counter that resets at midnight.
4. **Timer** — Simple countdown timer with one-click presets (`1m` to `60m`), mouse-wheel adjustment directly on the digits, or type any time like `90`, `1:30`, or `1h20m`.

### Zen mode (`z`)
Press **`z`** (or click `z zen` at the bottom) to hide all menus and buttons:
- On **Clock**, you see only the clock, date/weather, and background.
- On **System**, **Pomodoro**, and **Timer**, you see only the top status line (like `Shutdown at 11:30 PM`) and the big countdown.
- Press **`z`**, **`Esc`**, or **double-click** anywhere to bring the bars back.

### Make it yours (`c`)
Press **`c`** (or click `c customize` in the bottom bar) to open **Customize** with a live preview:

- **15 built-in themes** — Choose *System* (matches your own terminal colors) or pick from Catppuccin, Tokyo Night, Nord, Dracula, Gruvbox, Solarized, One Dark, Rosé Pine, Kanagawa, and Everforest from a live-preview popup menu.
- **Backgrounds** — Pick between **World map** (on by default), **Mountains**, **Waves**, **Topography**, **Starfield**, **Dot grid**, or **Off**, and tint it with any color you like.
- **125 pixel fonts** — Open the visual Font Gallery (`/` in Customize) to browse samples and search by name.
- **Bring your own fonts** — Drop any `.ttf` or `.otf` font file (pixel fonts look sharpest) into `~/.config/tickr/fonts/` (`%USERPROFILE%\.config\tickr\fonts\` on Windows) and restart Tickr. They'll show up under the **Custom** tab in the font gallery.
- **Weather** — Uses free Open-Meteo data (no account or API key needed). On Linux and macOS it picks your city from your system timezone automatically; on any OS (recommended on Windows), open *Customize → Weather → Location* and search for your city.

---

## Handy shortcuts

Forgot a key? Press **`?`** at any time inside Tickr to see the full cheat sheet, or click any shortcut along the bottom bar.

| Key | What it does |
|---|---|
| `Alt+1` `Alt+2` `Alt+3` `Alt+4` | Switch tabs (Clock, System, Pomodoro, Timer) |
| `[` / `]` | Previous / next tab |
| `1` `2` `3` `4` | System: choose Log out, Suspend, Reboot, or Shutdown |
| `z` | Turn Zen mode on or off |
| `c` | Open Customize |
| `?` | Show all keyboard & mouse shortcuts |
| `q` or `Ctrl+C` | Quit (asks first if a timer or shutdown is active) |
| `Space` | Start / pause Timer or Pomodoro, or start the System timer |
| `r` | Reset Timer / Pomodoro, or cancel System timer |
| `+` / `-` | Add or remove time (1 minute; 5 minutes on System) |
| `e` | Type a custom time (e.g. `1:30`, `1h20m`, `11:30 pm`) |
| `n` | Pomodoro: skip to the next focus/break phase |
| `s` `w` `b` `d` `t` `k` | Toggle seconds, weather, background, day, date, week number |

### Useful startup options
You can also pass flags when launching Tickr from your terminal:
- `tickr --zen` — start straight in Zen mode
- `tickr --tab pomodoro` — open directly on a specific tab (`clock`, `system`, `pomodoro`, `timer`)
- `tickr --timer 25m` — jump straight into a 25-minute countdown
- `tickr --fake-power` — test the System tab safely without actually shutting down or sleeping your PC
- `tickr --no-color` — run in plain monochrome (also respects `NO_COLOR=1`)

---

## Uninstalling (Linux & macOS)

If you installed Tickr with `--install` or `./install.sh`, run:

```sh
tickr --uninstall
```

It lets you choose whether to keep your settings or delete them (and makes a safety backup of your settings and custom fonts first — nothing is ever deleted without asking). On Windows, simply delete `tickr.exe`.

---

## Want to build it yourself?

If you prefer building from the source code instead of using a prebuilt download, you'll need **Go 1.27.3 or newer**. Download or clone this project, open a terminal in its folder, and run:

- **Linux & macOS:**
  ```sh
  go build -o tickr ./cmd/tickr
  ./tickr
  ```
  *(You can also run `make build`, `make test`, or `make install`.)*

- **Windows (PowerShell):**
  ```powershell
  go build -o tickr.exe ./cmd/tickr
  .\tickr.exe
  ```

---

## Where your settings live

Your preferences save automatically — you never have to edit these files by hand, though you can if you want:

- **Settings:** `~/.config/tickr/config.toml` (`%USERPROFILE%\.config\tickr\config.toml` on Windows)
- **Custom fonts:** `~/.config/tickr/fonts/`
- **Saved state (Pomodoro count & last weather):** `~/.local/state/tickr/state.json`

## Credits

- Built-in pixel fonts come from [bit](https://github.com/paulilaaso/bit) (`ansifonts`) and belong to their respective authors (each font's author and license is shown in Customize).
- Weather data is provided by [Open-Meteo](https://open-meteo.com).
- The chime sound was created for Tickr and is free to use.
- The open-source libraries Tickr uses are listed, with their licenses, in [THIRD_PARTY_LICENSES.txt](THIRD_PARTY_LICENSES.txt).

## License & maintainer

Tickr is made and maintained by [pr83-glitch](https://github.com/pr83-glitch). Found a bug or have an idea? [Open an issue](https://github.com/pr83-glitch/tickr/issues).

Tickr's code is released under the [MIT License](LICENSE): you can use, change, and share it freely, as long as you keep the copyright notice. It comes with no warranty.

The built-in fonts keep their own licenses (CC0, CC BY 4.0, SIL OFL 1.1, GPL-2.0, 0BSD, or MIT); see [FONT_LICENSES.txt](FONT_LICENSES.txt).
