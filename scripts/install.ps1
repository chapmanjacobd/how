$ErrorActionPreference = "Stop"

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
