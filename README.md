# Hyprland Settings

A native GUI (built with [Gio](https://gioui.org)) for editing your Hyprland
configuration. It supports both the classic `hyprland.conf` syntax and the
newer Lua-based `hyprland.lua` format, auto-detecting whichever one you have
at `~/.config/hypr/`.

## Requirements

- Go 1.24+
- A running Hyprland (or other Wayland) session
- `hyprctl` on your `$PATH` (used for the Reload button)

## Install

Build and install the binary plus a desktop entry:

```sh
make build            # just builds ./hyprland-settings
sudo make install     # installs to /usr/local/bin + /usr/local/share/applications
```

No sudo? Install to your user directory instead:

```sh
make install PREFIX=$HOME/.local
```

Make sure `$HOME/.local/bin` is on your `$PATH` if you do this.

To remove it later:

```sh
sudo make uninstall            # or: make uninstall PREFIX=$HOME/.local
```

## Quick start

1. Launch it from your app launcher ("Hyprland Settings"), or from a
   terminal:

   ```sh
   hyprland-settings
   ```

2. Pick a section from the sidebar (General, Monitors, Keybindings, etc.).
   Each one shows the relevant part of your config as plain editable text.
3. Make your changes.
4. Use the toolbar buttons:
   - **Save** — writes your changes to disk (a `.bak` backup of the
     previous file is made automatically).
   - **Reload** — runs `hyprctl reload` without saving.
   - **Save + Reload** — does both, so Hyprland picks up your changes
     immediately.
5. Check the status bar at the bottom for confirmation or error messages.

### Notes on the Lua format

If your config is `hyprland.lua`, most of it (monitors, keybindings, window
rules, look & feel, etc.) is fully structured and editable per-section. Parts
the app can't model — comments, local variables, loops, and other custom Lua
— are preserved verbatim in the **Advanced Lua** section and written back
unchanged. Saving does regenerate the structured parts of the file fresh, so
comments/formatting there won't be preserved across a save, and any
keybindings that used Lua variables (e.g. a shared `mainMod`) will show up
with their resolved literal value (e.g. `"SUPER + Q"`) instead.
