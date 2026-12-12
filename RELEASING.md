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
git tag -a v1.0.0 -m "how v1.0.0"
git push origin v1.0.0
```

The Release workflow runs these jobs:

1. `verify` checks formatting, `go vet`, recipe cleanup, and the test suite.
2. `windows-smoke` builds a native Windows binary and checks Windows config
   paths, `doctor`, PowerShell initialization, and completions.
3. `release` builds Linux, macOS, and Windows archives for amd64 and arm64.
4. The release job smoke-tests each Windows zip before publishing.
5. Each archive contains the binary, `LICENSE`, `NOTICE`, and `README.md`.
6. `checksums.txt` contains the SHA-256 of every archive.
7. The release is created with generated notes. Edit the notes to call out
   highlights, breaking changes, and any first-run download requirements.

## Post-release verification

Download an archive and check it:

```console
sha256sum -c checksums.txt
tar xzf how_v1.0.0_linux_amd64.tar.gz
./how --version
```

Also verify the module install path:

```console
go install github.com/chapmanjacobd/how@v1.0.0
how --version
```

For a Windows zip, use PowerShell rather than a package manager:

```powershell
Expand-Archive .\how_v1.0.0_windows_amd64.zip .\how-release
& .\how-release\how_v1.0.0_windows_amd64.exe --version
& .\how-release\how_v1.0.0_windows_amd64.exe doctor
```

Confirm the release notes, archive names, and `checksums.txt` are attached to
the GitHub release.

## Snapshot updates

The tldr and cheat revisions are pinned in `internal/manifest/manifest.go`.
Update them with `make bump-snapshots`, review the diff, run `make check`, and
release the change as a patch or minor version. The index name includes the
snapshot revisions, so clients rebuild their index after upgrading.
