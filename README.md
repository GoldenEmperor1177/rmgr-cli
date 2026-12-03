# rmgr

The command-line client for Resource Manager, for Linux and WSL. It does what the web app does, with the same permissions: agents see their own projects, project admins manage their projects, and the platform admin manages everything.

## Install

```sh
curl -fsSL https://raw.githubusercontent.com/GoldenEmperor1177/rmgr-cli/main/install.sh | sh
```

The script downloads the build for your machine (x86-64 or arm64) from the latest release, checks its SHA-256 against the published checksums, and installs it as `~/.local/bin/rmgr`. You can also download a binary from the [releases page](https://github.com/GoldenEmperor1177/rmgr-cli/releases/latest) yourself.

- Update: `rmgr update`
- Uninstall: `rm ~/.local/bin/rmgr && rm -r ~/.config/rmgr`

## Sign in

```sh
rmgr login --server https://your-server
```

Your server's address is on the Docs page of your Resource Manager. The terminal shows a link and a code. Open the link in a browser where you are signed in, check the machine name, type the code and approve. No password is typed into the terminal.

A sign-in lasts 90 days and renews whenever it is used. `rmgr sessions` lists your signed-in machines, and the Docs page in the web app can revoke them. The sign-in is saved in `~/.config/rmgr/config.json`, readable only by you.

## Use

```sh
rmgr dashboard
rmgr project website
rmgr chat website --follow
rmgr calendar --from 2027-01-01 --to 2027-01-31
```

`rmgr help` lists every command. A project can be named by its id or by a unique part of its name.

## For scripts and AI agents

- `--json` prints the server's JSON instead of tables.
- Exit codes: `0` ok, `1` error, `2` not signed in, `3` not allowed, `4` not found.
- `RMGR_SERVER` and `RMGR_TOKEN` override the saved server and sign-in.
- An agent signs in like a person: it shows you the link and code, you approve it, and it acts as you.

## Build (maintainers)

Needs Go 1.24 or newer.

```sh
go build -o rmgr .
```

Releases are built by GitHub Actions when a `v*` tag is pushed.

## Licence

All rights reserved. The code is public to read, and the releases may be used as a client for Resource Manager, but it may not be copied, modified, redistributed or reused. See [LICENSE](LICENSE).
