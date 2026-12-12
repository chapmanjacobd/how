$ErrorActionPreference = "Stop"

$repoRoot = Split-Path -Parent $PSScriptRoot
Push-Location $repoRoot
try {
  go test ./internal/config ./internal/xdg
  if ($LASTEXITCODE -ne 0) { throw "Windows path tests failed" }
  go build -trimpath -o how.exe .
  if ($LASTEXITCODE -ne 0) { throw "Windows build failed" }

  $root = Join-Path $env:RUNNER_TEMP "how-windows-smoke"
  $appData = Join-Path $root "AppData\Roaming"
  $localAppData = Join-Path $root "AppData\Local"
  $configDir = Join-Path $appData "how"
  New-Item -ItemType Directory -Force $configDir | Out-Null
  $env:APPDATA = $appData
  $env:LOCALAPPDATA = $localAppData
  $env:XDG_CONFIG_HOME = ""
  $env:XDG_DATA_HOME = ""
  $env:XDG_CACHE_HOME = ""
  [IO.File]::WriteAllText(
    (Join-Path $configDir "config.toml"),
    "model_dir = '~\models\smoke'`n"
  )

  $version = & .\how.exe --version | Out-String
  if ($LASTEXITCODE -ne 0 -or $version -notmatch "^how ") {
    throw "Windows --version smoke check failed: $version"
  }
  $doctor = & .\how.exe doctor 2>&1 | Out-String
  if ($LASTEXITCODE -ne 0) { throw "Windows doctor failed: $doctor" }
  $expectedConfig = Join-Path $configDir "config.toml"
  $expectedModel = Join-Path $env:USERPROFILE "models\smoke"
  foreach ($expected in @(
      "config:        $expectedConfig",
      "data:          $(Join-Path $localAppData 'how')",
      "cache:         $(Join-Path $localAppData 'how')",
      "model dir:     $expectedModel"
    )) {
    if (-not $doctor.Contains($expected)) {
      throw "doctor output is missing '$expected':`n$doctor"
    }
  }

  $init = & .\how.exe init powershell | Out-String
  if ($LASTEXITCODE -ne 0 -or $init -notmatch "Set-PSReadLineKeyHandler") {
    throw "PowerShell init smoke check failed: $init"
  }
  $completion = & .\how.exe completions powershell | Out-String
  if ($LASTEXITCODE -ne 0 -or $completion -notmatch "Register-ArgumentCompleter") {
    throw "PowerShell completion smoke check failed: $completion"
  }
}
finally {
  Pop-Location
}
