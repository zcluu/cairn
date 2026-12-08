# Cairn - uninstall agent hooks
# Intended for a one-liner:
#   irm https://your-cairn-host/uninstall.ps1 | iex
#
# NOTE: this file is deliberately ASCII-only and has no param() and no exit.
#   - param() cannot be fed through iex
#   - exit would close your PowerShell window
#   - ASCII means Windows PowerShell 5.1 parses it correctly even without a BOM
#
# Optional env vars:
#   CAIRN_URL    service base, default: the host serving this script
#   CAIRN_HOME   target home dir (for testing)
#   CAIRN_PURGE  set to 1 to also delete ~/.cairn config and script

# Everything runs inside its own scope: "iex" executes in the caller's scope,
# so without this the $ErrorActionPreference below would leak into your session.
& {

$ErrorActionPreference = "Stop"

$Url = if ($env:CAIRN_URL) { $env:CAIRN_URL } else { "__CAIRN_BASE__" }
$Base = if ($env:CAIRN_HOME) { $env:CAIRN_HOME } else { $HOME }
$Dir = Join-Path $Base ".cairn"
$Target = Join-Path $Dir "rd_hook.py"

function Find-Python {
    foreach ($c in @("python", "python3", "py")) {
        $cmd = Get-Command $c -ErrorAction SilentlyContinue
        if (-not $cmd) { continue }
        try {
            $out = & $c -c "print(1)" 2>$null
            if ("$out".Trim() -eq "1") { return $c }
        } catch { }
    }
    return $null
}

$py = Find-Python
if (-not $py) {
    Write-Host "No usable python found - remove the hooks from your agent configs manually." -ForegroundColor Red
    return
}

if (-not (Test-Path $Target)) {
    New-Item -ItemType Directory -Force -Path $Dir | Out-Null
    Write-Host "==> downloading rd_hook.py from $Url"
    Invoke-WebRequest -Uri "$Url/rd_hook.py" -OutFile $Target -UseBasicParsing `
        -Headers @{ "User-Agent" = "Cairn-Hook/1.0" }
}

$argv = @($Target, "uninstall", "--url", $Url)
if ($env:CAIRN_HOME) { $argv += @("--home", $env:CAIRN_HOME) }
if ($env:CAIRN_PURGE) { $argv += "--purge" }

& $py @argv
}
