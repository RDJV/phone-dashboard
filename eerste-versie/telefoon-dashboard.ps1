# Telefoon-dashboard: toont GPU/CPU-status op een Android-telefoon via USB (adb reverse).
# Starten: dubbelklik start-dashboard.cmd. Stoppen: Ctrl+C.
param(
    [int]$Port = 8765,
    [string]$Serial = '',                                  # alleen nodig bij meerdere Android-apparaten
    [string]$LhmUrl = 'http://localhost:8085/data.json',   # LibreHardwareMonitor, voor CPU-temperatuur
    [string]$AdbPath = '',
    [string]$SmiPath = ''
)
$ErrorActionPreference = 'Continue'
$ProgressPreference = 'SilentlyContinue'
$inv = [Globalization.CultureInfo]::InvariantCulture

function Find-Tool($given, $name, $candidates) {
    if ($given) { return $given }
    $c = Get-Command $name -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($c) { return $c.Source }
    foreach ($p in $candidates) { if ($p -and (Test-Path -LiteralPath $p)) { return $p } }
    return $null
}
$smi = Find-Tool $SmiPath 'nvidia-smi' @("$env:SystemRoot\System32\nvidia-smi.exe", "$env:ProgramFiles\NVIDIA Corporation\NVSMI\nvidia-smi.exe")
$adb = Find-Tool $AdbPath 'adb' @("$env:LOCALAPPDATA\Android\Sdk\platform-tools\adb.exe", "$env:LOCALAPPDATA\Android\android-sdk\platform-tools\adb.exe", "${env:ProgramFiles(x86)}\Android\android-sdk\platform-tools\adb.exe", "$PSScriptRoot\platform-tools\adb.exe")

function To-Num($s) {
    $n = 0.0
    if ([double]::TryParse(("$s").Trim(), [Globalization.NumberStyles]::Float, $inv, [ref]$n)) { return $n }
    return $null
}

function Get-Gpus {
    if (-not $smi) { return }
    $q = 'index,name,temperature.gpu,utilization.gpu,memory.used,memory.total,power.draw,power.limit,fan.speed,clocks.gr'
    foreach ($line in @(& $smi "--query-gpu=$q" '--format=csv,noheader,nounits' 2>$null)) {
        $f = "$line".Split(',')
        if ($f.Count -lt 10) { continue }
        [pscustomobject]@{
            index = To-Num $f[0]; name = $f[1].Trim() -replace '^NVIDIA (GeForce )?', ''
            temp = To-Num $f[2]; load = To-Num $f[3]; memUsed = To-Num $f[4]; memTotal = To-Num $f[5]
            power = To-Num $f[6]; powerMax = To-Num $f[7]; fan = To-Num $f[8]; clock = To-Num $f[9]
        }
    }
}

$script:lhmRetry = [DateTime]::MinValue
function Get-CpuTemp {
    if ([DateTime]::UtcNow -lt $script:lhmRetry) { return $null }
    try { $root = Invoke-RestMethod -Uri $LhmUrl -TimeoutSec 2 -ErrorAction Stop }
    catch { $script:lhmRetry = [DateTime]::UtcNow.AddSeconds(30); return $null }
    $temps = @{}
    $stack = New-Object System.Collections.Stack
    $stack.Push($root)
    while ($stack.Count) {
        $n = $stack.Pop()
        if ("$($n.Value)" -match '^\s*(-?\d+)(?:[.,](\d+))?\s*\S*C\s*$') {
            $temps["$($n.Text)"] = To-Num ("{0}.{1}" -f $Matches[1], $(if ($Matches[2]) { $Matches[2] } else { '0' }))
        }
        foreach ($c in @($n.Children)) { if ($c) { $stack.Push($c) } }
    }
    foreach ($pat in 'Tctl', '^CPU Package$', '^Core Average$') {
        foreach ($k in $temps.Keys) { if ($k -match $pat) { return $temps[$k] } }
    }
    return $null
}

$script:cache = $null
$script:cacheAt = [DateTime]::MinValue
function Get-StatsJson {
    if ($script:cache -and ([DateTime]::UtcNow - $script:cacheAt).TotalMilliseconds -lt 900) { return $script:cache }
    $load = $null; $ramUsed = $null; $ramTotal = $null
    try {
        # CIM-klassen in plaats van Get-Counter: die laatste heeft vertaalde namen op Nederlandse Windows
        $load = [double](Get-CimInstance Win32_PerfFormattedData_PerfOS_Processor -Filter "Name='_Total'" -ErrorAction Stop).PercentProcessorTime
        $os = Get-CimInstance Win32_OperatingSystem -ErrorAction Stop
        $ramTotal = [math]::Round($os.TotalVisibleMemorySize / 1MB, 1)
        $ramUsed = [math]::Round(($os.TotalVisibleMemorySize - $os.FreePhysicalMemory) / 1MB, 1)
    } catch { }
    $o = [ordered]@{
        gpus = @(Get-Gpus)
        cpu  = [ordered]@{ load = $load; temp = (Get-CpuTemp) }
        ram  = [ordered]@{ used = $ramUsed; total = $ramTotal }
    }
    $script:cache = ConvertTo-Json $o -Depth 5 -Compress
    $script:cacheAt = [DateTime]::UtcNow
    return $script:cache
}

$script:phone = $null
$script:lastMsg = ''
function Say($m) { if ($m -ne $script:lastMsg) { Write-Host $m; $script:lastMsg = $m } }
function Connect-Phone {
    if (-not $adb) { return }
    $rows = @(& $adb devices -l 2>$null | Where-Object { $_ -match '^\S+\s+(device|unauthorized|offline)\b' })
    if ($Serial) { $rows = @($rows | Where-Object { $_.StartsWith($Serial) }) }
    $ready = @($rows | Where-Object { $_ -match '^\S+\s+device\b' })
    if (-not $ready.Count) {
        $script:phone = $null
        if ($rows -match 'unauthorized') { Say 'Telefoon gevonden: tik op het scherm op "USB-foutopsporing toestaan".' }
        else { Say 'Wachten op telefoon... (USB-foutopsporing aan? kabel met data?)' }
        return
    }
    $pick = $ready | Where-Object { $_ -match 'model:SM_A5' } | Select-Object -First 1
    if (-not $pick) {
        if ($ready.Count -gt 1) { Say 'Meerdere Android-apparaten gevonden; geef er een op met -Serial.'; $ready | Out-Host; return }
        $pick = $ready[0]
    }
    $id = ($pick -split '\s+')[0]
    & $adb -s $id reverse "tcp:$Port" "tcp:$Port" 2>$null | Out-Null
    if ($LASTEXITCODE -ne 0) { Say 'adb reverse mislukt (vereist Android 5 of nieuwer).'; return }
    if ($script:phone -ne $id) {
        & $adb -s $id shell svc power stayon usb 2>$null | Out-Null
        & $adb -s $id shell am start -a android.intent.action.VIEW -d "http://localhost:$Port/" 2>$null | Out-Null
        $script:phone = $id
        Say "Dashboard geopend op telefoon $id. Tik op het scherm voor volledig scherm."
    }
}

$html = [IO.File]::ReadAllBytes((Join-Path $PSScriptRoot 'dashboard.html'))
$listener = New-Object System.Net.HttpListener
$listener.Prefixes.Add("http://localhost:$Port/")
try { $listener.Start() } catch { Write-Host "Poort $Port is al in gebruik. Draait het dashboard al?"; exit 1 }

Write-Host "Dashboard: http://localhost:$Port/   (stoppen met Ctrl+C)"
if (-not $smi) { Write-Host 'LET OP: nvidia-smi niet gevonden, dus geen GPU-gegevens.' }
if (-not $adb) { Write-Host 'LET OP: adb niet gevonden. Installeer met: winget install Google.PlatformTools  en start daarna opnieuw.' }

$next = [DateTime]::MinValue
try {
    $task = $listener.GetContextAsync()
    while ($true) {
        if ([DateTime]::UtcNow -ge $next) { Connect-Phone; $next = [DateTime]::UtcNow.AddSeconds(10) }
        if (-not $task.Wait(300)) { continue }
        $ctx = $task.Result
        $task = $listener.GetContextAsync()
        try {
            $res = $ctx.Response
            $res.Headers['Cache-Control'] = 'no-store'
            switch ($ctx.Request.Url.AbsolutePath) {
                '/'      { $res.ContentType = 'text/html; charset=utf-8'; $body = $html }
                '/stats' { $res.ContentType = 'application/json; charset=utf-8'; $body = [Text.Encoding]::UTF8.GetBytes((Get-StatsJson)) }
                default  { $res.StatusCode = 404; $body = [byte[]]@() }
            }
            $res.ContentLength64 = $body.Length
            $res.OutputStream.Write($body, 0, $body.Length)
            $res.Close()
        } catch { try { $ctx.Response.Abort() } catch { } }
    }
} finally {
    $listener.Close()
    if ($script:phone) {
        & $adb -s $script:phone shell svc power stayon false 2>$null | Out-Null
        & $adb -s $script:phone reverse --remove "tcp:$Port" 2>$null | Out-Null
    }
}
