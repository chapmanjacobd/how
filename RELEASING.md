# Releasing how

Releases are semver tags pushed to `main`. The tag starts the Release workflow,
which verifies the tree, builds every archive, writes checksums, and publishes a
GitHub release. Do not move a published tag; publish a new patch release instead.

## Versioning

| Change | Version bump |
|---|---|
| Bug fix with no behavior change | patch |
| New recipes, flags, or compatible behavior | minor |
| Breaking CLI, config, or output change | major |

`v1.0.0` was the first production release.

## Pre-release checklist

- [ ] `make check` passes.
- [ ] The new behavior is covered by a test, or the release notes explain why
      it is not.
- [ ] Run the first-run and rebuild paths with empty data and cache directories
      on Linux and macOS.
- [ ] From a clean Windows PowerShell profile, run `how index`, a query,
      `how index --rebuild`, `how doctor`, and
      `how init powershell | Out-String | Invoke-Expression`. Verify that
      config uses `%APPDATA%\how` and data/cache use `%LOCALAPPDATA%\how`.
      These checks use the release zip and do not require a package manager.
- [ ] `LICENSE` and `NOTICE` still cover every embedded recipe source. Release
      archives ship both files.
- [ ] The README install, usage, and first-run claims match the build.
- [ ] Snapshot bumps are in their own commit, made with `make bump-snapshots`
      and reviewed with `make check`.

## Tag and publish

```console
VERSION=v1.0.9 # replace with the release version
git tag -a "$VERSION" -m "how $VERSION"
git push origin "$VERSION"
```

The Release workflow runs these jobs:

1. `verify` checks formatting, `go vet`, recipe cleanup, and the test suite.
2. `build-release` builds Linux, macOS, and Windows archives for amd64 and
   arm64, checks both Windows zips on Ubuntu, writes `checksums.txt`, and
   uploads the complete `dist` directory as a short-lived, run-scoped artifact.
3. `linux-smoke` and `macos-smoke` download that exact artifact on native
   runners. Each resolves the runner architecture from the GitHub runner
   metadata (falling back to `uname`), executes the matching archive with
   `--version` and `doctor` using isolated XDG paths, and structurally checks
   the other architecture archive because it cannot execute natively.
4. `windows-smoke` downloads that exact artifact on a native Windows runner,
   checks the source-built Windows smoke path, and validates and extracts both
   generated Windows zips. It executes the archive matching the runner
   architecture (`amd64` on the standard x64 runner); the other architecture
   is structurally checked because an x64 runner cannot execute an arm64
   binary.
5. `release` runs only after `build-release` and all native smoke jobs succeed,
   downloads the same artifact, and publishes it.
6. Each archive contains the binary, `LICENSE`, `NOTICE`, and `README.md`.
7. `checksums.txt` contains the SHA-256 of every archive.
8. The release is created with generated notes. Edit the notes to call out
   highlights, breaking changes, and any first-run download requirements.

## Post-release verification

Download an archive and check it:

```console
VERSION=v1.0.9 # use the tag you released
sha256sum -c checksums.txt
tar xzf "how_${VERSION}_linux_amd64.tar.gz"
./how --version
```

Also verify the module install path:

```console
VERSION=v1.0.9 # use the tag you released
go install "github.com/chapmanjacobd/how@${VERSION}"
how --version
```

For a Windows zip, use PowerShell rather than a package manager:

```powershell
$Version = "v1.0.9" # use the tag you released
Expand-Archive ".\how_${Version}_windows_amd64.zip" ".\how-release"
& ".\how-release\how_${Version}_windows_amd64.exe" --version
& ".\how-release\how_${Version}_windows_amd64.exe" doctor
```

Confirm the release notes, archive names, and `checksums.txt` are attached to
the GitHub release.

## Snapshot updates

The tldr and cheat revisions are pinned in `internal/manifest/manifest.go`.
Update them with `make bump-snapshots`, review the diff, run `make check`, and
release the change as a patch or minor version. The index name includes the
snapshot revisions, so clients rebuild their index after upgrading.
