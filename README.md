# specto

Read GitHub issues and pull requests in the terminal: rendered markdown, inline images, comments.

```
specto 123                                        number; repository from the config file or this folder
specto repo#123                                   another repository of the same owner
specto owner/repo#123
specto https://github.com/owner/repo/issues/123   issue or pull request address
specto pr                                         pull request of the branch checked out here
specto pr 45                                      pull request 45 of this folder's repository
specto pr api#45                                  same as specto api#45
specto --demo                                     built-in sample ticket to check your styling setup, no network or token needed
specto --demo pr                                  built-in sample pull request
```

Linux only (including WSL).

## Install

Needs Go 1.21 or newer; Go fetches the exact toolchain the project asks for by itself.

```
go install github.com/cameronpyne-smith/specto@latest
```

The binary lands in `~/go/bin`. Put that on your `PATH` if it is not already:

```
echo 'export PATH="$PATH:$HOME/go/bin"' >> ~/.bashrc && source ~/.bashrc
```

Or from a clone:

```
git clone https://github.com/cameronpyne-smith/specto.git
cd specto
go install .
```

Check it runs, before any GitHub setup:

```
specto --demo
```

## GitHub access

specto needs a token that can read the repositories whose tickets you open. It looks in this order:

1. The `GITHUB_TOKEN` environment variable.
2. The GitHub CLI, if you are signed in: `gh auth login`.

For a token you create yourself, a classic token needs the `repo` scope for private repositories; a fine-grained token needs read access to Issues and Pull requests.

## Configuration

Nothing is required. Without a config file, `specto 123` uses the GitHub repository of the folder you are in (its `origin` remote).

The optional config file is `~/.config/specto/config.json` (`$XDG_CONFIG_HOME/specto/config.json` if that is set):

```json
{
  "tickets": {
    "owner/code-repo": "owner/tickets-repo",
    "*": "owner/default-repo"
  },
  "images": "auto"
}
```

- `tickets` says where a bare number is looked up.
  - `"owner/code-repo": "owner/tickets-repo"`: in a clone of `owner/code-repo`, tickets come from `owner/tickets-repo`.
  - `"*"`: the repository to use everywhere else, whatever folder you are in.
  - Order of precedence: a repository named on the command line, then the entry for this folder's repository, then `"*"`, then this folder's own repository.
  - `repo#123` takes its owner from `"*"` if that is set, otherwise from this folder's repository. Names are not case-sensitive.
  - `specto pr` and `specto pr 45` ignore these settings and always mean this folder's own repository.
- `images` is one of `auto` (default), `sixel`, `blocks` or `off`. Set it only if detection picks wrongly.

## Terminal setup

- **Images**: drawn as real pictures in terminals that support sixel (Windows Terminal 1.22 or newer does), otherwise as coloured block characters.
- **tmux**: 3.4 or newer, built with sixel support, with this line in `~/.tmux.conf`. Replace `xterm-256color` with the value of `$TERM` outside tmux if yours differs.

  ```
  set -as terminal-features ',xterm-256color:RGB:strikethrough:sixel:hyperlinks'
  ```

  Then `tmux source-file ~/.tmux.conf`, detach and attach again. If images in `specto --demo` still look blocky inside tmux but sharp outside it, tmux is not passing sixel through.
- **Bold in Windows Terminal**: bold is shown as a brighter colour by default, which is invisible on normal text. Settings → Defaults → Appearance → Intense text style → Bold font.
- **Copying with `y`**: inside tmux this needs `set -s set-clipboard on` in `~/.tmux.conf`; tmux otherwise ignores a program's request to set the clipboard.
- **Links**: Ctrl-click opens them.
- **Selecting text with the mouse**: hold Shift, because specto uses the mouse wheel for scrolling.

## Keys

| Key | Action |
| --- | --- |
| `j` / `k`, arrows, mouse wheel | scroll a line |
| `Ctrl-d` / `Ctrl-u` | scroll half a page |
| `Space` / `b`, `PgDn` / `PgUp` | scroll a page |
| `gg` / `G`, `Home` / `End` | top / end |
| `]` / `[` | next / previous comment |
| `n` / `N` | next / previous image |
| `Enter` | open the selected image full-pane (`Esc` or `q` to go back) |
| `+` / `-` / `0` | in an open image: zoom in, zoom out, fit the pane |
| `h` `j` `k` `l` or arrows | in a zoomed image: move around it |
| `o` | fold or unfold all details blocks, passed checks, bot comments and resolved threads |
| `t` | show or hide events (pushes, closes, review requests); shown on pull requests, hidden on tickets |
| `Tab` | pull requests: switch between the conversation and the changed files |
| `l` | list the tickets and pull requests linked or mentioned here; `Enter` opens one in place |
| `Backspace` | go back to the previous ticket or pull request |
| `/` | search this view; `n` / `N` then move between matches, `Esc` clears the search |
| `y` | copy the pull request's branch name, or a ticket's address, to the clipboard |
| `Y` | copy the address |
| `r` | reload the ticket |
| `q`, `Ctrl-c` | quit |

In the files view of a pull request:

| Key | Action |
| --- | --- |
| `]` / `[` | next / previous file |
| `n` / `N` | next / previous hunk |
| `Enter` | fold or unfold the current file |
| `o` | fold or unfold every file |

Generated files (lock files and the like) and very large diffs start folded.

When the output is not a terminal (`specto 123 | less`), specto prints the ticket as plain text instead.

## Development

```
go test ./...
```

Some tests drive the real program inside a private tmux server and are skipped if tmux is not installed or with `-short`.
