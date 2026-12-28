# Tests and builds the Windows version only. Needs Go (winget install GoLang.Go).
# The version number is in VERSION. If something fails, the previous build stays in place.
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
$version = (Get-Content VERSION -Raw).Trim()
$env:CGO_ENABLED = '0'
function Invoke-Go {
    & go @args
    if ($LASTEXITCODE -ne 0) { throw "go $($args[0]) failed; nothing was replaced." }
}
Invoke-Go run ./tools/winres rsrc_windows_amd64.syso # name, version and logo of the exe
Invoke-Go vet ./...
Invoke-Go test -count=1 ./...
$new = 'dist.new\windows\phone-dashboard.exe'
Invoke-Go build -trimpath -buildvcs=false -ldflags '-s -w -H windowsgui' -o $new .
$got = (& ".\$new" -version | Out-String).Trim()
if ($got -ne $version) { throw "The build reports version '$got', expected '$version'." }
New-Item -ItemType Directory -Force dist\windows | Out-Null
Move-Item -Force $new dist\windows\phone-dashboard.exe
Remove-Item -Recurse -Force dist.new
# The checksums of a full build are no longer right now; build.sh makes them again.
if (Test-Path dist\SHA256SUMS) { Remove-Item dist\SHA256SUMS }
Write-Host "Version $version is in dist\windows."
