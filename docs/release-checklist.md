# Release checklist

Do this on the oldest supported Rex (1.0.1) and on the newest preview. It changes the real Rex on the machine, so back up `init.lua` first and note both current theme IDs. Themes saved during the test must be deleted by hand in Rex's Settings.

| | |
|---|---|
| Date | |
| HexRex | |
| Rex app and `rex --version` | |
| macOS and processor | |

- [ ] The full test suite passes on a Mac with Rex, including the plugin test.
- [ ] Preview with a shell, Neovim, `less` and a coding agent open. No stray characters or distracting flicker.
- [ ] Preview with one pane paused by Ctrl-S. HexRex doesn't freeze.
- [ ] Esc, quitting and closing the floating pane each restore every pane.
- [ ] Force-quit HexRex, then reopen it. The colors come back.
- [ ] Save a light theme, a dark theme and a pair, in both light and dark mode, **with Remote Control off**.
- [ ] Enter and Esc still work normally in other panes while HexRex is open, and after it closes.
- [ ] Decline the theme download, then accept it. Repeat with the network off.
- [ ] Install, update and uninstall through Homebrew.
- [ ] Install, update and uninstall through rexpkg, as far as Part 4 allows.
- [ ] Install both ways at once. `hexrex doctor` explains it.
- [ ] After uninstalling, Rex starts cleanly and `init.lua` is as it was.
- [ ] A build downloaded with a browser opens on Apple silicon. Note any macOS warning and add it to the README.
- [ ] Rex is back to the owner's own themes.

## After publishing

- [ ] Fill in the formula with `tools/release/formula.sh VERSION checksums.txt`, and update the tap. Full releases only.
- [ ] Open the registry pull request with `packaging/rexpkg/plugin.json` and `recipe.json`. When it's merged, install with `rexpkg install hexrex` and add that to the README.
