# HexRex

![HexRex: a pixel-art t-rex with a beret and a curled mustache, palette in hand, painting a terminal window on an easel](media/banner.svg)

Browse, preview, and save color themes for the [Rex](https://www.superlogical.com/rex) terminal.

Move through the list and every terminal pane in the tab changes color as you go. Press Enter to keep a theme, or Esc to get your own colors back.

- 693 themes built in, a third of the popular ones light. Another 618 are one download away.
- Set a theme as your current one, or choose separate themes for light and dark mode.
- Search, favorites, and recent themes, plus one key to compare with your own colors.
- Make your own theme. Pick a few colors, go color by color, or start from a theme you like. HexRex suggests the rest.

| Dark | Light |
|---|---|
| ![HexRex with a list of popular dark themes on the left, and the colors of Catppuccin Mocha on the right](media/browse-dark.png) | ![HexRex with a list of popular light themes on the left, and the colors of Rose Pine Dawn on the right](media/browse-light.png) |

## What you need

A Mac, and Rex 1.0.1 or newer.

## Install

**With rexpkg, once listed**

> HexRex is waiting for [its listing](https://github.com/bedirhangull/rex-plugin-registry/pull/103) in the plugin registry. Until that's merged, `rexpkg install hexrex` won't find it, so use Homebrew.

```sh
rexpkg install hexrex
```

[rexpkg](https://github.com/bedirhangull/rexpkg) is a community tool that installs Rex plugins. If you don't have it, first run `brew install bedirhangull/tap/rexpkg` and `rexpkg init`.

You don't need `hexrex setup`, because rexpkg loads HexRex for you. If you installed HexRex another way, remove it first. [Options](#options) go in `rexpkg/options.lua`.

- Update: `rexpkg update hexrex`
- Remove: `rexpkg remove hexrex`

**With Homebrew**

```sh
brew install d-daemon/tap/hexrex
hexrex setup
```

`hexrex setup` shows the lines it wants to add to your Rex config, asks first, and makes a backup.

- Update: `brew upgrade hexrex`, then `rex config reload`
- Remove: `hexrex uninstall`, then `brew uninstall hexrex`

**By hand**

Pick a folder that will stay where it is, such as `~/Apps/hexrex`. On an Intel Mac, replace `arm64` with `amd64`.

```sh
mkdir -p ~/Apps/hexrex
curl -fL https://github.com/d-daemon/hexrex/releases/latest/download/hexrex_darwin_arm64.tar.gz | tar -xz -C ~/Apps/hexrex
~/Apps/hexrex/hexrex setup
```

If you download the archive from [Releases](https://github.com/d-daemon/hexrex/releases) with a browser instead, macOS may refuse to open HexRex, because it isn't signed with an Apple developer certificate. The commands above avoid that. Each release also has a `checksums.txt`.

To update, run the `curl` line again, then `rex config reload`. To remove HexRex, run `~/Apps/hexrex/hexrex uninstall`, then delete the folder. Add `--purge` to delete your favorites, downloaded themes, and the themes you made too.

`hexrex setup --dry-run` and `hexrex uninstall --dry-run` show what would change, and change nothing. If something seems wrong, run `hexrex doctor`.

After installing by hand, type `~/Apps/hexrex/hexrex` wherever this page or HexRex says `hexrex`. If you moved the folder, or changed how you install HexRex, run `setup` again to update your Rex config.

## Use

Open Rex's command palette and choose **HexRex: Browse Themes**.

| Key | Does |
|---|---|
| `↑` `↓` or `j` `k` | move through the themes. `↑` at the top goes to the end, and `↓` at the end goes to the top |
| `←` `→` or `Shift`+`Tab` `Tab` | previous or next list: popular dark, popular light, all, light, dark, favorites, recent, mine |
| `/` | search the current list by name or author. `←` and `→` search the other lists |
| `Enter` | use this theme now |
| `s` | set it for light or dark mode only |
| `f` | add to favorites, or remove |
| `c` | compare with your original colors |
| `n` | make a new theme |
| `e` | make your own version of this theme, or edit it if it's yours |
| `x` | delete a downloaded theme |
| `?` | help |
| `Esc` | back, or close and restore your colors |

If HexRex is ever killed and leaves its colors behind, open it again or run `hexrex restore`.

`Enter` saves the theme and shows it right away. If Rex is in the other mode, HexRex switches Rex to light or dark, and it stays there. To follow macOS again, set Color Scheme to Auto in Rex Settings > Interface > Appearance.

## Make a theme

Press `n` and choose how to start. Every change shows in your panes right away.

![The theme editor, with a list of colors, sliders for lightness, strength, and hue, suggested colors, and a warning about text that is hard to read](media/editor.png)

| Key | Does |
|---|---|
| `Tab` | next part: colors, sliders, suggestions, warnings |
| `←` `→` on a slider | adjust. Hold `Shift` for bigger steps |
| `[` `]`, `-` `=`, `,` `.` | lightness, strength, and hue, from anywhere |
| `#` | type a color, such as `#7aa2f7` |
| `1` to `8` | use a suggestion |
| `l` | mark a color as yours, or give it back |
| `a`, `r` | turn auto-fill on or off, or refill the other colors once |
| `u`, `U` | undo, redo |
| `c` | compare with how it was |
| `f`, `F`, `m` | fix this warning, fix all, keep mine |
| `s`, `x` | save, export as a theme file |

- Colors you pick are marked `*`. HexRex never changes them without asking.
- Unfinished work is kept as a draft. Find it in the Mine tab, where you can also edit (`e`), rename (`R`), export (`x`), and delete (`d`) your themes.
- HexRex keeps your themes in `~/.local/state/hexrex/mine`.
- The warnings about contrast and color blindness are a guide. They can't promise that a theme works for everyone.
- Saving a changed theme again adds a second copy to Rex, because Rex has no way to replace one.
- Your themes use the standard colors 16 to 255.

## Options

HexRex binds no key unless you ask. To set one, add `key` to the block that `hexrex setup` put in your Rex config, then run `rex config reload`:

```lua
if ok then pcall(hexrex.setup, { bin = "/path/to/hexrex", key = "cmd+shift+t" }) end
```

With rexpkg, set options in `rexpkg/options.lua` beside your Rex config instead. You don't need `bin` there:

```lua
["hexrex"] = { key = "cmd+shift+t" },
```

| Option | Default | |
|---|---|---|
| `key` | none | opens HexRex |
| `bin` | filled in by `hexrex setup`, not needed with rexpkg | full path to the `hexrex` program |
| `state_dir` | `~/.local/state/hexrex` | where favorites, downloads, and your own themes are kept |

## What it reads, runs, and downloads

Rex plugins aren't sandboxed, so here is everything HexRex touches.

- **Reads** the list of panes in the current tab, Rex's saved theme settings, and whether macOS is in light or dark mode. `setup`, `uninstall`, and `doctor` also read your Rex config.
- **Writes** color codes to the terminals in the current tab during a preview, and its own files in `~/.local/state/hexrex`. Exporting a theme writes one file where you choose. `setup` and `uninstall` change your Rex config, after showing you the change and making a backup.
- **Asks Rex** to import a theme, to change your light or dark theme, and to switch between light and dark mode if the theme wouldn't show otherwise. Only when you save.
- **Runs** `rex`, `/bin/ps`, and `/usr/bin/defaults`. The plugin's short notices use `/bin/sh` and `/bin/sleep`.
- **Downloads** nothing unless you say yes to the extra themes. That fetches one file from GitHub and checks it against a known checksum. There is no tracking and no update check.

## Known limits

- macOS and local sessions only.
- Rex has no command for deleting a theme. Themes you save stay until you delete them in Rex's Settings.
- A program that set its own terminal colors before a preview may lose them.
- Someone viewing the same session on another device probably sees the preview too. This hasn't been tested.
- A pane that is paused or closing may be skipped, and a pane opened during a preview may keep its colors.
- Rex's saved theme settings aren't documented, so a Rex update could turn off some features.
- Most of the downloadable themes have no confirmed license. HexRex marks them.

## Other tools

Rex's own theme picker, in its command palette, already previews its built-in themes live. If those are all you need, you don't need HexRex.

## Development

You need Go 1.27.

```sh
make check   # formatting, tests, and the theme catalog
make build   # dist/hexrex
```

Tests use a stand-in for Rex and temporary folders. They never touch your real Rex.

## Credits

The themes come from [iTerm2-Color-Schemes](https://github.com/mbadolato/iTerm2-Color-Schemes), collected by Mark Badolato and many contributors. [THEMES.md](THEMES.md) lists the author, license, and source of each built-in theme. If one is yours and you'd like the credit changed or the theme removed, please open an issue.

HexRex is [MIT licensed](LICENSE). It is an independent project, not made or endorsed by Superlogical, the makers of Rex.
