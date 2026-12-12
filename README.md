# how

**how** turns a natural-language request into a shell command. It is a local,
offline-first alternative to [API-backed terminal helpers](https://github.com/antonmedv/howto):
no API keys or telemetry, and it runs offline once its data is cached.

```console
$ how "list all container hostnames"
docker ps -q | xargs -r docker inspect -f '{{.Config.Hostname}}'

$ how "find files larger than 100mb"
find {{path}} -type f -size +100M

$ how exiftool rename to modified date
exiftool '-filename<DateTimeOriginal' -d %Y-%m-%d_%H-%M-%S%%lc.%%e {{path/to/directory}} -r -ext jpg
```

It works well as a shell widget: type a description on the command line, press
<kbd>Ctrl</kbd>+<kbd>G</kbd>, and the description is replaced with the best
matching command.

## Install

```console
go install github.com/chapmanjacobd/how@latest
```

Requires Go 1.26 or newer. Or build from a checkout:

```console
git clone https://github.com/chapmanjacobd/how
cd how
go install .
```

For a machine without Go, download the latest stable Linux, macOS, or Windows
binary. On Linux and macOS, the release API selects the current version and
matching architecture, so this does not depend on a versioned URL that will go
stale:

```console
set -eu
repo=chapmanjacobd/how
os=$(uname -s | tr '[:upper:]' '[:lower:]')
arch=$(uname -m)
case "$arch" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) printf 'Unsupported architecture: %s\n' "$arch" >&2; exit 1 ;;
esac
case "$os" in
  linux|darwin) suffix="_${os}_${arch}.tar.gz" ;;
  *) printf 'Unsupported operating system: %s\n' "$os" >&2; exit 1 ;;
esac

release_json=$(curl --fail --silent --show-error --location \
  -H 'Accept: application/vnd.github+json' \
  "https://api.github.com/repos/$repo/releases/latest")
asset_name=$(printf '%s' "$release_json" | jq -er --arg suffix "$suffix" '
  [.assets[] | select(.name | endswith($suffix)) | .name][0]
')
asset_url=$(printf '%s' "$release_json" | jq -er --arg suffix "$suffix" '
  [.assets[] | select(.name | endswith($suffix)) | .browser_download_url][0]
')
tmpdir=$(mktemp -d)
trap 'rm -rf "$tmpdir"' EXIT
archive="$tmpdir/$asset_name"
curl --fail --silent --show-error --location "$asset_url" --output "$archive"
tar -xzf "$archive" -C "$tmpdir"
install -d "$HOME/.local/bin"
install -m 755 "$tmpdir/${asset_name%.tar.gz}" "$HOME/.local/bin/how"
```

This requires `curl`, `jq`, and `tar`. Add `~/.local/bin` to `PATH` if needed.

### Windows PowerShell

The Windows release asset is a zip containing a versioned `how_*.exe` binary,
`LICENSE`, `NOTICE`, and this README. PowerShell can install it without Go or
an external package manager:

```powershell
$repo = "chapmanjacobd/how"
$archName = if ($env:PROCESSOR_ARCHITEW6432) {
    ($env:PROCESSOR_ARCHITEW6432).ToLowerInvariant()
} else {
    ($env:PROCESSOR_ARCHITECTURE).ToLowerInvariant()
}
$arch = switch ($archName) {
    "amd64" { "amd64"; break }
    "arm64" { "arm64"; break }
    default { throw "Unsupported Windows architecture: $archName" }
}

$release = Invoke-RestMethod `
    -Headers @{ Accept = "application/vnd.github+json" } `
    "https://api.github.com/repos/$repo/releases/latest"
$asset = $release.assets |
    Where-Object { $_.name -like "*_windows_${arch}.zip" } |
    Select-Object -First 1
if ($null -eq $asset) {
    throw "No Windows $arch release asset was found"
}

$temp = Join-Path ([IO.Path]::GetTempPath()) "how-$([guid]::NewGuid())"
$installDir = Join-Path $HOME "bin"
try {
    New-Item -ItemType Directory -Force $temp, $installDir | Out-Null
    $zip = Join-Path $temp $asset.name
    Invoke-WebRequest $asset.browser_download_url -OutFile $zip
    Expand-Archive -Path $zip -DestinationPath $temp
    $binary = [IO.Path]::ChangeExtension($asset.name, ".exe")
    Copy-Item (Join-Path $temp $binary) (Join-Path $installDir "how.exe") -Force

    $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
    if (-not (($userPath -split ";") -contains $installDir)) {
        $newPath = if ([string]::IsNullOrWhiteSpace($userPath)) {
            $installDir
        } else {
            "$installDir;$userPath"
        }
        [Environment]::SetEnvironmentVariable("Path", $newPath, "User")
    }
    $env:Path = "$installDir;$env:Path"
    & (Join-Path $installDir "how.exe") --version
} finally {
    Remove-Item $temp -Recurse -Force -ErrorAction SilentlyContinue
}
```

The script installs to `$HOME\bin`, updates the user `PATH`, and supports the
`amd64` and `arm64` release zips. Open a new PowerShell session if another
terminal does not see the updated `PATH`.

If the shell cannot find `how` after installing, see
[Troubleshooting](#troubleshooting).

After installing or upgrading, finish the one-time setup before the first query:

```console
$ how index
```

Install scripts and package maintainers can run the same command as a
post-install step. `make install` and `make install-local` run it automatically;
pass `WARM=0` to skip it for offline builds or staged package installs.

On Windows, run the same setup and acceptance path from PowerShell:

```powershell
how index                         # first run: download and build the index
how "convert png to jpg"          # query the local index
how index --rebuild               # force a rebuild from pinned snapshots
how doctor                        # verify Windows paths and cache status
how init powershell | Out-String | Invoke-Expression
```

The first `how index` downloads the pinned model and snapshots and captures
available local documentation. `--rebuild` repeats that work even when an
index is present. `doctor` does not download anything, and `init powershell`
prints the widget setup for `$PROFILE`.

## First run

The first query downloads the pinned model files and two source snapshots, then
verifies their checksums:

| Asset | Size | Location |
|---|---:|---|
| `blink-8M` static embedding model | ~30 MB | `$XDG_DATA_HOME/how/models/blink-8M/` |
| tldr-pages snapshot | ~7 MB | `$XDG_CACHE_HOME/how/` |
| cheat/cheatsheets snapshot | ~100 KB | `$XDG_CACHE_HOME/how/` |

On Windows, the model, index, and downloads use
`%LOCALAPPDATA%\how\`; the configuration file uses
`%APPDATA%\how\config.toml`.

It then embeds the reference entries and captures options, documented value
choices, and completion value types from local man pages and completion files,
caching a ~10 MB index in `$XDG_DATA_HOME/how/index/`. The man page pass can
take a minute or more; on a terminal it shows a progress bar and the page being
read. After setup, queries are local and CPU-only.

```console
$ how "convert png to jpg"      # downloads and indexes on first use
```

Setup is idempotent: **how** reuses cached model files and source archives. It
downloads only missing files and writes the index only after a complete build,
so a partial index never exists.

**how** removes superseded indexes and snapshot archives from the default
cache locations after a cache hit or a successful rebuild. The index name
includes the recipe-book fingerprint, so upgrading **how** rebuilds the
index when its built-in recipes change.

After setup, queries access the network only when the index is missing,
or when a model or snapshot changes.

## Why this design

A small generative model is tempting, but a 1.5B model is still roughly 1 GB of
weights and can produce a plausible-looking `rm -rf` or `git reset --hard` for
a harmless request. **how** instead retrieves from a curated reference table:

1. BM25 over command titles, descriptions, and command text.
2. Static embeddings from [Model2Vec](https://github.com/MinishLab/model2vec)
   for paraphrase matching (`movie` → video, `folder` → directory).
3. A small recipe book of common tasks, so frequent requests do not depend
   on whether a reference page includes the exact example.

   Recipes that use a particular shell's syntax carry that shell family tag:
   bash loops are hidden in fish, and fish builtins are hidden in bash.
   PowerShell cmdlets and cmd builtins have the same tags, as do elvish,
   xonsh, and Murex recipes.

   Recipes that only run on Unix-like systems carry a Unix platform tag.
   Recipes that need a particular desktop environment carry an X11, Wayland,
   Windows, or macOS tag, so desktop commands match your session.
4. Placeholder filling for URLs, hosts, ports, sizes, and file extensions
   that appear in the request. Paths, sources, and destinations are always left
   as `{{placeholders}}` for you to fill in.
5. A small boost for commands whose program is installed on the current
   `PATH`, while still allowing a missing tool to be returned when it is the
   only relevant match.

**how** is deterministic, starts in well under a second on a laptop, uses
about 30 MB of model weights, and returns only commands that come from a
reviewed reference table. It does not invent command families.

### Grounded composition

A retrieved table entry can also be composed within its own family when the
request adds a supported modifier. For example:

```console
$ how "list all container hostnames with port"
docker ps -a --format '{{.Names}}\t{{.Ports}}'
```

The base command, allowed flags, and column vocabulary come from the reference
table and a small family-specific grammar for `docker ps --format`. If the
request does not name a supported field, `how` returns the matched entry
unchanged.

This is deliberately not free-form generation: the composer can rearrange
known fields, but it cannot invent a new command or flag.

### Local man pages and completions

For modifiers that are options, `how` uses the local man page and shell
completion files for the matched command:

```console
$ how "remove files recursively"
rm --recursive {{path}}

$ how "docker ps without truncating"
docker ps --no-trunc -a

$ how "git log with graph"
git log --graph --oneline ...

$ how "list files sort by size"
ls --sort=size -l ...

$ how "git log since yesterday"
git log --since=yesterday --oneline ...

$ how "curl output to file"
curl --output {{path}} -O {{url}}
```

Only options found in local documentation are eligible. A flag already present
in the command is not added twice. If no local documentation exists, the table
entry is unchanged.

Value-taking options are added only when `how` can ground the value:

- the man page documents a closed set of choices, such as
  `ls --sort=WORD` with `none`, `size`, `time`, and `extension`;
- the request supplies the value, such as `since yesterday` or
  `--since='2 weeks ago'`; or
- a completion file says the value is a file, directory, user, host, URL, or
  command, in which case the value stays as a `{{placeholder}}`.

A conservative fallback also recognises words from an option description when
the description is not negated and the match is unambiguous. It accepts either
two distinct matching words or one rare, longer word that occurs in only one
documented option. Short or widely shared words never select a flag on their
own, and a tie or narrow lead between options returns no change. This is
deliberately narrow:
it cannot turn an unrelated request into a flag merely because the two share
one common word.

The index captures this vocabulary while it is built. Recipes are processed
first, and a progress bar reports the work on a terminal. Commands the catalog
does not cover are still looked up from `man` and the standard bash, zsh, and
fish completion directories at query time, so they behave as before.
Completion files enrich man page options with value types and documented
choices instead of replacing the man page option list. After installing or
updating man pages, run `how index --rebuild` to refresh the captured options.
The lookup downloads nothing.

The index is compiled from the [tldr-pages](https://github.com/tldr-pages/tldr)
and [cheat/cheatsheets](https://github.com/cheat/cheatsheets) snapshots
pinned in `internal/manifest/manifest.go`, plus the curated recipes in
`internal/recipes/book/`.

Each recipe file name declares the platform, shell, or display environment
it applies to, so recipe entries contain only a title, description, command,
and keywords. Fields appear in platform, shell, display order.

For example, `platform-unix--shell-posix.json` holds Unix POSIX recipes,
`shell-bash+zsh.json` holds recipes that work in bash and zsh,
`platform-windows--shell-powershell.json` holds PowerShell recipes on Windows,
and `platform-windows--shell-cmd.json` holds cmd upgrades and debloat tweaks.
The display field covers X11 and Wayland; Windows and macOS desktop recipes
live in their platform files.

Distro-specific package-manager recipes from Fedora, openSUSE, and Debian
setup notes live in `platform-linux.json` with the distribution name in
their keywords, so `how "enable rpmfusion on fedora"` finds the Fedora
command.

Recipes for quality-of-life CLI replacements such as eza, bat, fd, ripgrep,
fzf, zoxide, delta, btop, and dust cover the modern tooling the setup notes
install.

The recipe book also covers shell, Git, terminal, container, cloud, database,
language, media, accounting, and AI agent command-line tools.

Some recipes are adapted from public TIL collections such as
[simonw/til](https://github.com/simonw/til),
[woodruffw/til](https://github.com/woodruffw/til),
[ryancheley/til](https://github.com/ryancheley/til),
[jwworth/til](https://github.com/jwworth/til), and
[thoughtbot/til](https://github.com/thoughtbot/til), and from the author's
setup notes in
[chapmanjacobd/computer](https://github.com/chapmanjacobd/computer).
Commands that appear in more than one source are indexed once, with tldr
taking precedence over cheat.

Some recipes are also adapted from the
[chazeon/my-navi-cheats](https://github.com/chazeon/my-navi-cheats),
[isene/cheats](https://github.com/isene/cheats),
[m42martin/navi-cheats](https://github.com/m42martin/navi-cheats),
[papanito/cheats](https://github.com/papanito/cheats), and
[denisidoro/cheats](https://github.com/denisidoro/cheats) navi cheat sheets,
and from the tldr-derived
[denisidoro/navi-tldr-pages](https://github.com/denisidoro/navi-tldr-pages)
snapshot.

Some recipes are also adapted from the command examples in
[srsudar/eg](https://github.com/srsudar/eg), the web discovery, port scanning,
Active Directory enumeration, credential-access, and reverse-shell examples in
[infosecstreams/cheat.sheets](https://github.com/infosecstreams/cheat.sheets),
and the Unix, Linux, and systems-programming command examples in
[johannst/notes](https://github.com/johannst/notes).

Some recipes are also adapted from the Bash and HashiCorp Vault snippets in
[jayamorin/rtfm](https://github.com/jayamorin/rtfm).

## User and project recipes

Add your own recipes without rebuilding the index. A user-wide file lives at
`$XDG_CONFIG_HOME/how/recipes.json` and is available everywhere. A project
file lives at `.how-recipes.json` in the project root, or any parent of the
current directory, and is only available while you are inside that project.

```json
[
  {
    "title": "Deploy staging",
    "description": "Build and deploy the service to staging",
    "command": "make deploy ENV=staging",
    "keywords": ["deploy", "staging"]
  },
  {
    "title": "Open the service dashboard",
    "description": "Open the staging dashboard in a browser",
    "command": "xdg-open https://staging.example.com",
    "platform": "linux",
    "display_server": "x11"
  }
]
```

The file uses the same array shape as the built-in recipe book. Each entry
needs `title`, `description`, and `command`; `keywords` is optional. Unlike the
built-in book, a user entry may also declare `platform`, `shell`, and
`display_server`, using the values supported for user recipes. `platform`
accepts `common`, `unix`, or a named platform; `shell` accepts a shell family;
and `display_server` accepts `common`, `x11`, or `wayland`. Invalid files are
reported instead of being ignored.

`how` looks for `.how-recipes.json` from the current directory upward and uses
the nearest file. Commit it with the project so commands specific to that
codebase, such as its deploy or test command, travel with the code. Project
recipes rank above the global reference table when they match, but they are
only loaded inside their project. User-wide recipes are always available and
receive the normal recipe boost. Both kinds appear in `how random`,
`how gallery`, and `--json` output, where project entries carry
`"project": true`.

## Usage

```console
how <description>                 print the best command
how -n 3 <description>            print three candidates
how --explain <description>       show the matched entry and score
how -v, --verbose <description>   show detailed match diagnostics
how --json <description>          print machine-readable results
how --table <description>         print a description and command table
how --no-description <description>
                                  print only commands on stdout
how --lexical <description>       rank with BM25 only
how --platform osx <description>  search macOS tldr pages
how --shell fish <description>    show recipes for a specific shell family
how --display-server x11 <description>
                                  show recipes for a specific display environment
how -- <description beginning with a hyphen>
                                  search a query that starts with -
how random [-n 3] [--json] [--table] [--verbose]
                                  print random commands from the index
how gallery [--all] [--query TEXT] [--platform NAME] [--shell NAME]
            [--display-server NAME] [--no-color]
                                  browse the reference table in a read-only TUI
```

In normal output, each command printed on stdout is preceded by its
`# title — description` line on stderr. That line is red on an interactive
terminal; set `NO_COLOR` to keep stderr plain. `--json` emits only JSON, while
`--table` keeps the description beside the command on stdout. Pass
`--no-description` when another program consumes stdout and the descriptions
would be noise.

When ranking evidence is weak, `-v` or `--verbose` labels the human-readable
result as a low-confidence match. JSON results carry the same `"confidence"`
field so scripts can decide how to handle it. If no relevant command is found,
stderr suggests either relaxing exhausted platform, shell, or display filters
or trying a shorter description.

Queries can also come from stdin:

```console
$ echo "list open ports" | how
ss -tulpn
```

`how random` picks commands at random from the same reference table. It honors
the platform, shell, and display-environment filters, so `how random --shell
fish` filters out recipes for other shells. Add `-n 3` for several commands or
`--table` to browse descriptions and commands together.

The active shell comes from `$SHELL` when it is set. On Windows, where
`$SHELL` is usually unset, **how** checks the parent process first, then
`PSModulePath` and `ComSpec`. This distinguishes PowerShell from cmd even
though `PSModulePath` is defined system-wide.

The executable name in `$SHELL` also selects elvish, xonsh, and Murex
recipes. Recipes that need a specific shell family are filtered out:
`fish_add_path` is hidden in bash, bash loops are hidden in fish, and
PowerShell cmdlets are hidden in both.

Use `--shell common` to keep only shell-independent recipes, or
`--shell bash`, `--shell zsh`, `--shell fish`, `--shell nushell`,
`--shell elvish`, `--shell xonsh`, `--shell murex`, `--shell powershell`,
`--shell cmd`, or `--shell posix` to inspect another family.

Recipes that only run on Unix-like systems are tagged `unix` or `linux`, so a
Windows session does not suggest `find`, `systemctl`, or POSIX-only pipelines.
Commands that also work on Windows, such as Git, Docker, and FFmpeg, remain
available.

The active display environment is `windows` on Windows, `macos` on macOS,
and on other systems comes from `$XDG_SESSION_TYPE`, with `$WAYLAND_DISPLAY`
and `$DISPLAY` as fallbacks.

Recipes that only work in one environment are filtered out: `xclip` and
`x11grab` are hidden outside X11, while `wl-copy` and `wf-recorder` are
hidden outside Wayland. Windows sessions use `clip` in cmd or
`Set-Clipboard` in PowerShell, and macOS sessions use `pbcopy`.

Use `--display-server common` to keep only environment-independent
recipes, or `--display-server x11`, `--display-server wayland`,
`--display-server windows`, and `--display-server macos` to inspect another
environment.

### Shell integration

```console
# bash
eval "$(how init bash)"

# zsh
eval "$(how init zsh)"

# fish
how init fish | source

# PowerShell
how init powershell | Out-String | Invoke-Expression
```

Add `--pick` to choose from the top results with
[fzf](https://github.com/junegunn/fzf) instead of inserting the best match:

```console
# bash
eval "$(how init bash --pick)"

# zsh
eval "$(how init zsh --pick)"

# fish
how init fish --pick | source

# PowerShell
how init powershell --pick | Out-String | Invoke-Expression
```

If `fzf` is not installed, the picker falls back to the best match, so the
integration still works without it.

For a permanent installation, put the same command in your shell startup file:

```bash
# ~/.bashrc
eval "$(how init bash)"
```

```zsh
# ~/.zshrc
eval "$(how init zsh)"
```

```fish
# ~/.config/fish/config.fish
how init fish | source
```

```powershell
# $PROFILE
how init powershell | Out-String | Invoke-Expression
```

For cmd.exe, install [Clink](https://chrisant996.github.io/clink/) and save
`how init cmd` as `%LocalAppData%\clink\how.lua`. Reload Clink or start a new
Clink-enabled cmd.exe session. Stock cmd.exe has no programmable input buffer,
so the widget and completions require Clink.

The widget uses the current command line as the query. Type a description,
press <kbd>Ctrl</kbd>+<kbd>G</kbd>, and edit the returned command before
pressing Enter.

> [!NOTE]
> Without Clink, run `how init powershell` from PowerShell, or use the Git Bash
> integration instead.

### Picking from several results

`how -n 5` prints the top five candidates. Pipe them through
[fzf](https://github.com/junegunn/fzf) to choose one:

```console
$ how -n 5 "find files larger than 100mb" | fzf
```

The built-in widget inserts the best match by default. Run `how init <shell>
--pick` to choose from the top five with fzf instead, or wire your own picker.
For zsh:

```zsh
_how_pick() {
  BUFFER=$(how -n 5 -- "$BUFFER" | fzf --height 40% --reverse)
  CURSOR=${#BUFFER}
  zle reset-prompt
}
zle -N _how_pick; bindkey '^G' _how_pick
```

### Gallery

`how gallery` opens the installed-command slice of the reference table in a
full-screen, read-only browser. It never executes a command: <kbd>Enter</kbd>
prints the selected command after closing the browser, and <kbd>c</kbd> copies
it with the terminal's OSC 52 clipboard sequence. Use `--all` to include
commands whose program is not installed on `PATH`.

```console
$ how gallery
$ how gallery --query docker --platform linux --shell fish
$ how gallery --all
```

The left pane groups entries by command name. A family with more than one entry
gets a heading and indented child rows showing the rest of the command and its
description; a command with a single entry stays on one line. The right pane
shows the full description, command, source, and applicability tags. Library
tabs split the catalog into recipes, tldr, cheat, user, and project entries.
Search filters across titles, descriptions, commands, and keywords, requiring
every typed word to match.

| Key | Action |
|---|---|
| <kbd>↑</kbd>/<kbd>↓</kbd>, <kbd>j</kbd>/<kbd>k</kbd> | Move the selection |
| <kbd>PgUp</kbd>/<kbd>PgDn</kbd>, <kbd>←</kbd>/<kbd>→</kbd> | Page |
| <kbd>g</kbd>/<kbd>G</kbd>, <kbd>Home</kbd>/<kbd>End</kbd> | First or last command |
| <kbd>/</kbd> | Search |
| <kbd>Tab</kbd>, <kbd>f</kbd>/<kbd>F</kbd> | Next or previous library |
| <kbd>c</kbd> | Copy the command with OSC 52 |
| <kbd>Enter</kbd> | Print the command and close |
| <kbd>q</kbd>, <kbd>Ctrl</kbd>+<kbd>C</kbd> | Close without printing |

The gallery needs an interactive terminal. For a pipe or a log, use
`how random --table` instead.

### Completions

```console
# bash
eval "$(how completions bash)"

# zsh
eval "$(how completions zsh)"

# fish
how completions fish | source

# PowerShell
how completions powershell | Out-String | Invoke-Expression
```

For cmd.exe, save `how completions cmd` as
`%LocalAppData%\clink\completions\how.lua` in a UTF-8 file. The completion
script requires Clink 1.3.23 or newer.

The scripts complete **how**'s own subcommands, flags, platform names, shell
families, and display environments.

## Configuration

Configuration is optional. The file is read from
`$XDG_CONFIG_HOME/how/config.toml` (normally `~/.config/how/config.toml`).

```toml
# The default model.
model = "blink-8M"

# Print more candidates by default.
results = 1

# auto uses the current OS. Other values include common, linux, osx,
# windows, android, freebsd, netbsd, openbsd, and sunos.
platform = "auto"

# Optional overrides. Relative paths resolve under $XDG_DATA_HOME/how.
# model_dir = "models/my-model"
# index = "index/my-index.idx"
```

A custom `index` path is treated as user-managed: `how` reuses a compatible
file even when pinned snapshots or built-in recipes change, and does not remove
or replace it automatically. If the file is missing or incompatible, `how`
rebuilds it at that path; pass `how index --rebuild` to force a rebuild. Delete
it or point `index` elsewhere to pick up new snapshot revisions.

Path overrides may be absolute or relative to the data directory. A `~/...`
prefix expands to the current user's home directory; Windows also accepts the
native `~\...` spelling.

Environment variables override the file:

| Variable | Meaning |
|---|---|
| `HOW_MODEL` | Model name |
| `HOW_MODEL_DIR` | Custom model directory |
| `HOW_INDEX` | Custom index file |
| `HOW_PLATFORM` | Platform filter for tldr pages and recipes (cheat sheets are platform-neutral) |
| `HOW_RESULTS` | Default number of results |

### Models

```console
$ how model --list
blink-8M               8M parameters, 256 dimensions, about 30 MB. The default.
potion-base-8M         8M parameters, 256 dimensions, about 30 MB. The previous default.
potion-code-16M-v2     16M parameters, 256 dimensions, about 32 MB. Tuned for code retrieval.
potion-retrieval-32M   32M parameters, 512 dimensions, about 130 MB. Retrieval-tuned, slower first download.
```

Changing the model in the config builds a separate index:

```toml
model = "potion-retrieval-32M"
```

To use any compatible Model2Vec export, point `model_dir` at a directory
containing `model.safetensors`, `tokenizer.json`, and `config.json`.

### Refreshing data

```console
how model --force        # download the model again
how index --rebuild      # rebuild from the pinned snapshots
how index --tldr DIR     # build from a local tldr checkout instead
how index --cheat DIR    # build from a local cheat/cheatsheets checkout instead
how doctor               # show paths, model/index status, and versions
```

A local `--tldr` or `--cheat` build replaces the cached index that queries use.
Run `how index --rebuild` to return to the pinned snapshots. An explicitly
requested local directory must contain pages or sheets. An empty or missing
directory causes an error, not a silently incomplete index.

## XDG paths

| Purpose | Default |
|---|---|
| Config | `$XDG_CONFIG_HOME/how/config.toml` |
| Model | `$XDG_DATA_HOME/how/models/<model>/` |
| Index | `$XDG_DATA_HOME/how/index/` |
| Downloads | `$XDG_CACHE_HOME/how/` |

Relative `XDG_*` values are ignored, as the XDG specification requires.

On Windows, where the XDG variables are usually unset, config defaults to
`%APPDATA%\how` and data and downloads default to `%LOCALAPPDATA%\how`.
Absolute `XDG_*` variables still override those defaults on every platform.

## What it does not do

- It does not execute commands. It prints them; you review and run them.
- It does not invent a command family. Composition is limited to whitelisted
  grammars over columns, plus documented options and values captured from local
  man pages or completion files for the matched command.
- It does not invent option values. It adds a value-taking option only when the
  value is documented, supplied in the request, or left as a typed placeholder,
  and it does not add a flag that is already present in the command.
- It always leaves path, source, and destination `{{placeholders}}` for you to
  fill in. It only fills values that can be recovered confidently, such as
  URLs, hosts, ports, sizes, and file extensions.
- It is English-first. The embedding model is trained mostly on English, and
  the tldr and cheat pages used are the English ones.

Always read a command before running it, especially anything involving
`sudo`, `rm`, `dd`, `mkfs`, or a remote host.

## Troubleshooting

### `how` is not found after install

`go install` writes binaries to `$(go env GOBIN)` when `GOBIN` is set;
otherwise it uses `$(go env GOPATH)/bin`. The destination is not always on
`PATH` by default, so add the applicable directory for your shell:

```bash
# bash — ~/.bashrc
export PATH="$PATH:$(go env GOPATH)/bin"
```

```zsh
# zsh — ~/.zshrc
export PATH="$PATH:$(go env GOPATH)/bin"
```

```fish
# fish — run once; fish_add_path persists the change
fish_add_path (go env GOPATH)/bin
```

```powershell
# PowerShell — $PROFILE
$env:Path += ";$(go env GOPATH)\bin"
```

```bat
:: cmd — current session only
for /f "delims=" %i in ('go env GOPATH') do set "PATH=%PATH%;%i\bin"
```

Restart the shell or reload the startup file, then run `how doctor` to confirm
that `how` resolves and the expected paths are in use.

## Development

```console
make            # build ./bin/how
make check      # gofmt check, go vet, recipe check, and tests
make lint       # golangci-lint with autofix
make test-race  # tests with the race detector
make install    # go install, then prebuild the cache
make install-local  # install to ~/.local/bin, then prebuild the cache
make warm       # prebuild the cache from ./bin/how without installing
make bump-snapshots # update pinned tldr/cheat revisions (maintainers)
```

Or call the Go tools directly:

```console
go test ./...
go vet ./...
go build -o how .
```

The CI workflow in `.github/workflows/ci.yml` tests Linux, macOS, and Windows,
and runs separate formatting, race-detector, and cross-build jobs. On Windows,
use the `go` commands directly. The `make` targets assume a POSIX shell.
Tagged releases verify the tree, then build Linux, macOS, and Windows archives
for amd64 and arm64 in `.github/workflows/release.yml`. See
[RELEASING.md](RELEASING.md) for the release checklist.

`make bump-snapshots` resolves the latest tldr and cheat commits, recomputes
their checksums, and rewrites `internal/manifest/manifest.go`. Review the diff
and run `make check` before committing the new pins.

The model/tokenizer tests use recorded token IDs from the real tokenizer in
`internal/model/testdata/`. The search tests use hand-written reference
entries, and the tldr and cheat parser tests use small synthetic pages.

## Licenses and attribution

- **how** code: MIT. See [LICENSE](LICENSE).
- **tldr-pages** data: CC BY 4.0. The compiled index contains descriptions and
  commands derived from tldr-pages. See [NOTICE](NOTICE).
- **cheat/cheatsheets** data: CC0 1.0. The compiled index contains descriptions
  and commands derived from cheat/cheatsheets. See [NOTICE](NOTICE).
- **chapmanjacobd/computer** setup notes: ISC. Some recipes are adapted from
  the Fedora, openSUSE, Debian, and Windows setup scripts in that repository.
  See [NOTICE](NOTICE).
- **kevinslin/static-s3-cloudfront-site**: Apache 2.0. Some S3, ACM,
  CloudFront, and Route 53 recipes are adapted from its deployment scripts.
  See [NOTICE](NOTICE).
- **denisidoro/cheats** data: CC0 1.0. Some recipes are adapted from its navi
  cheat sheet command examples. See [NOTICE](NOTICE).
- **denisidoro/navi-tldr-pages**: CC BY 4.0, derived from tldr-pages. Some
  recipes are adapted from its generated navi cheat files. See
  [NOTICE](NOTICE).
- **srsudar/eg** examples: MIT. Some recipes are adapted from its command
  example pages. See [NOTICE](NOTICE).
- **infosecstreams/cheat.sheets**: Apache 2.0. Some recipes are adapted from
  its web discovery, port scanning, Active Directory enumeration,
  credential-access, and reverse-shell command examples. See [NOTICE](NOTICE).
- **isene/cheats**: public domain (Unlicense). Some recipes are adapted from
  its desktop, display, disk, media, and system-monitoring command examples.
  See [NOTICE](NOTICE).
- **m42martin/navi-cheats**: Apache 2.0. Some recipes are adapted from its
  Bash readline vi-mode, ANSI-C Unicode, Vim tab and window-resize, and Cargo
  package-update command examples. See [NOTICE](NOTICE).
- **papanito/cheats**: CC0 1.0. Some recipes are adapted from its navigation
  cheat sheet command examples. See [NOTICE](NOTICE).
- **jayamorin/rtfm**: MIT. Some recipes are adapted from its Bash
  parameter-expansion, array, file-test, error-trap, shell-option, glob-ignore,
  and HashiCorp Vault command examples. See [NOTICE](NOTICE).
- **johannst/notes**: MIT. Some recipes are adapted from its Unix, Linux, shell,
  binary-inspection, debugger, profiler, virtual-machine, and cross-compilation
  command examples. See [NOTICE](NOTICE).
- **chazeon/my-navi-cheats**: MIT. Some recipes are adapted from its Slurm,
  process inspection, tarball, and VSCode Remote cleanup examples. See
  [NOTICE](NOTICE).
- **sheepla/awesome-for-oneliner**: CC0 1.0. Some recipes are adapted from the
  one-liner tools and command examples linked from that list. See
  [NOTICE](NOTICE).
- **onceupon/Bash-Oneliner**: MIT. Some recipes are adapted from its shell,
  text-processing, system, networking, hardware, and data-wrangling one-liners.
  See [NOTICE](NOTICE).
- **ryancheley/til**: Apache 2.0. Some recipes are adapted from its shell, Git,
  GitHub, Atuin, just, Python, and command-line tips. See [NOTICE](NOTICE).
- **jwworth/til**: MIT. Some recipes are adapted from its shell, Git,
  PostgreSQL, tmux, SVG, and CircleCI tips. See [NOTICE](NOTICE).
- **thoughtbot/til**: CC BY 3.0. Some recipes are adapted from its bash,
  Docker, Git, Homebrew, HTML, and Vim tips. See [NOTICE](NOTICE).
- **simonw/til**: Apache 2.0. Some recipes are adapted from its command-line,
  data, and web tips. See [NOTICE](NOTICE).
- **woodruffw/til**: CC BY-SA 4.0. Some recipes are adapted from its
  command-line and systems tips. See [NOTICE](NOTICE).
- **the-book-of-secret-knowledge**: MIT. Some recipes are adapted from its
  shell, networking, TLS, DNS, process, and text-processing tips. See
  [NOTICE](NOTICE).
- **ixartz/knowledge**: CC BY 4.0. Some recipes are adapted from its
  command-line, Git, macOS, Kubernetes, Nix, GPG, zsh, and language toolchain
  tips. See [NOTICE](NOTICE).
- **obahareth/knowledge**: MIT. Some recipes are adapted from its Kubernetes,
  Docker, Ruby on Rails, and command-line tips. See [NOTICE](NOTICE).
- **Model2Vec `blink-8M`**, **`potion-base-8M`**, **`potion-code-16M-v2`**, and
  **`potion-retrieval-32M`**: MIT.
- The tokenizer fixture in `internal/model/testdata/` comes from the
  `potion-base-8M` model.
