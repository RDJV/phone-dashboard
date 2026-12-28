# Test en bouwt alleen de Windows-versie. Nodig: Go (winget install GoLang.Go).
# Het versienummer staat in VERSION. Mislukt er iets, dan blijft de vorige build staan.
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
$version = (Get-Content VERSION -Raw).Trim()
$env:CGO_ENABLED = '0'
function Invoke-Go {
    & go @args
    if ($LASTEXITCODE -ne 0) { throw "go $($args[0]) is mislukt; er is niets vervangen." }
}
Invoke-Go run ./tools/winres rsrc_windows_amd64.syso # naam, versie en logo van de exe
Invoke-Go vet ./...
Invoke-Go test -count=1 ./...
$new = 'dist.new\windows\telefoon-dashboard.exe'
Invoke-Go build -trimpath -buildvcs=false -ldflags '-s -w -H windowsgui' -o $new .
$got = (& ".\$new" -version | Out-String).Trim()
if ($got -ne $version) { throw "De build meldt versie '$got', verwacht '$version'." }
New-Item -ItemType Directory -Force dist\windows | Out-Null
Move-Item -Force $new dist\windows\telefoon-dashboard.exe
Remove-Item -Recurse -Force dist.new
# De controlesommen van een volledige build kloppen nu niet meer; build.sh maakt ze opnieuw.
if (Test-Path dist\SHA256SUMS) { Remove-Item dist\SHA256SUMS }
Write-Host "Versie $version staat in dist\windows."
