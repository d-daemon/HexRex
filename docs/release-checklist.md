# Release checklist

Do this on the oldest supported Rex (1.0.1) and on the newest preview. It changes the real Rex on the machine, so back up `init.lua` first and note both current theme IDs. Themes saved during the test must be deleted by hand in Rex's Settings.

| | |
|---|---|
| Date | |
| HexRex | |
| Rex app and `rex --version` | |
| macOS and processor | |

- [ ] The repository is public. Until then, nobody else can download a release.
- [ ] A beta tag, such as `v0.1.0-beta.1`, ran the release workflow. Its archives install from the address of that tag. `releases/latest` skips betas.
- [ ] If the themes were updated, each new project has its copyright line in `data/licenses/theme-copyrights.txt`.
- [ ] The full test suite passes on a Mac with Rex, including the plugin test.
- [ ] Preview with a shell, Neovim, `less` and a coding agent open. No stray characters or distracting flicker.
- [ ] Preview with one pane paused by Ctrl-S. HexRex doesn't freeze.
- [ ] Esc, quitting and closing the floating pane each restore every pane.
- [ ] Force-quit HexRex, then reopen it. The colors come back.
- [ ] Press Enter on a light theme and a dark theme, in both light and dark mode, **with Remote Control off**. Each shows right away.
- [ ] Press `s` and set a light theme and a dark theme for their own modes. Rex stays in the mode it was in.
- [ ] Esc closes HexRex, and the key mode bar at the bottom goes away.
- [ ] Enter and Esc still work normally in other panes while HexRex is open, and after it closes.
- [ ] Decline the theme download, then accept it. Repeat with the network off.
- [ ] Install, update and uninstall through Homebrew. After the update and a reload, the key mode bar shows the new version's keys without restarting Rex.
- [ ] Install, update and uninstall through rexpkg, as far as Part 4 allows.
- [ ] Install both ways at once. `hexrex doctor` explains it.
- [ ] After uninstalling, Rex starts cleanly and `init.lua` is as it was.
- [ ] A build downloaded with a browser opens on Apple silicon. Note any macOS warning and add it to the README.
- [ ] Rex is back to the owner's own themes.

## After publishing

- [ ] Run the install commands from the README, exactly as written, in a clean macOS account.
- [ ] Fill in the formula with `tools/release/formula.sh VERSION checksums.txt`, and update the tap. Full releases only.
- [ ] Open the registry pull request with `packaging/rexpkg/plugin.json` and `recipe.json`. When it's merged, install with `rexpkg install hexrex` and add that to the README.
