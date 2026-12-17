# agy-remote-help

Zero-dependency Go CLI that inspects live Antigravity CLI (`agy`) Remote Control daemon & `caffeinate` status on your Mac and prints (or copies) the exact commands to keep your machine reachable from phone/web—plus how to stop everything cleanly when you're done.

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
agy-remote-help --name my-mac  # Customize --name for `agy remote-control start`
```
