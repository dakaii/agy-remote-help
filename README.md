# agy-remote-help

Zero-dependency Go CLI that inspects live Antigravity CLI (`agy`) Remote Control daemon & `caffeinate` status on your Mac and prints (or copies) the exact commands to keep your machine reachable from phone/web—plus how to stop everything cleanly when you're done.

## Highlights

- Distinguishes standalone/`agy` `caffeinate` assertions from unrelated tool-bound `caffeinate` processes (such as `caffeinate -is cursor-agent worker ...`) so it never recommends killing another tool's sleep assertion
- Clarifies in `--brief` mode when the `agy remote-control` daemon is already running and only `caffeinate -is` is needed to keep the Mac awake
- Supports `--display` for `caffeinate -dims` when you also need the display awake (e.g. iOS/Android Simulator UI)

## Install

```sh
go install github.com/dakaii/agy-remote-help@latest
# or build directly into ~/.local/bin:
go build -o ~/.local/bin/agy-remote-help .
```

## Usage

```sh
agy-remote-help                # Show live daemon/caffeinate status + all commands
agy-remote-help --brief        # Fast one-line startup reminder for ~/.zshrc
agy-remote-help --copy         # Also copy the recommended command right now to clipboard
agy-remote-help --cmd          # Print only the command needed right now
agy-remote-help --display      # Recommend `caffeinate -dims` (also keep display awake)
agy-remote-help --name my-mac  # Customize --name for `agy remote-control start`
```
