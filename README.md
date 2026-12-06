# rmgr

The command-line client for Resource Manager, for Linux and WSL. It does what the web app does, with the same permissions: agents see their own projects, project managers manage their projects, and the platform admin manages everything.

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
rmgr point done website 3
rmgr task add website "Write the launch copy" --due 2027-01-20
rmgr say website "Copy is in review"
rmgr chat website --follow
rmgr remind "Send the invoice" --due 2027-01-31 --at 10:30
rmgr note edit 4
rmgr sub add website 2 "Write the header" --for priya
rmgr lead new "Priya Rao" --company Acme --req "A booking site" --next "Discovery call" --next-date 2027-01-12
rmgr lead log acme "Sent the intro email" --via email
rmgr brm show 3
rmgr brm log 3 --via whatsapp --with Roman --outcome "Agreed to review"   # follows the newest connection
rmgr brm link 3 41 --to "Anna" --note "same organization"                  # a via to another record
rmgr brm log 5 --via email --with Anna --from-link 7 --line "Introduction"  # a line from that link
```

`rmgr help` lists every command; the Docs page in Resource Manager shows the ones your account can use. Your permissions are the same as in the web app: agents work on their own projects, project managers manage their projects, and the platform admin manages users and projects.

- A project can be named by its id or a unique part of its name.
- A point by its number in `rmgr points P` or part of its title; a sub-point by its id, shown as `s12`.

Checking points everywhere you can see:

```
rmgr points --overdue                 # open points past their date
rmgr points --week --for me           # due in the next 7 days, with a sub-point for you
rmgr points --for "Darsh" --projects  # what someone has on projects
rmgr points --unassigned --leads      # lead points with a sub-point anyone can take
rmgr points summary                   # counts per project, lead and person
```
- A lead or a BRM ticket by its id or part of its name. Sales is for the Sales team; BRM is the platform admin's.
- A person by id, email or part of their name.
- Anything that deletes asks first; `--yes` skips the question.
- Passwords are only ever typed at a hidden prompt, never given as arguments.

## For scripts and AI agents

- `--json` prints the server's JSON instead of tables.
- Exit codes: `0` ok, `1` error, `2` not signed in, `3` not allowed, `4` not found.
- `--yes` skips confirmations; `rmgr note edit ID --from -` reads the note from standard input.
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
