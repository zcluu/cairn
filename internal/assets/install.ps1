# Cairn - install agent hooks (claude / codebuddy / codex / grok)
#
#   irm https://your-cairn-host/install.ps1 | iex
#
# No token needed - the hook endpoint accepts status posts without auth.
# Env vars: CAIRN_URL (service base), CAIRN_HARNESS (e.g. "claude,codex"),
#           CAIRN_HOME (target home dir, for testing).
#
# This file is deliberately ASCII-only, with no param() and no exit:
#   - param() cannot receive values through iex
#   - exit would close your PowerShell window
#   - ASCII parses correctly in Windows PowerShell 5.1 with or without a BOM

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
    Write-Host "No usable python found. Install Python 3.9+ and run this again." -ForegroundColor Red
    return
}

New-Item -ItemType Directory -Force -Path $Dir | Out-Null
Write-Host "==> downloading scripts from $Url"
foreach ($n in @("rd_hook.py", "cairn_mcp.py", "cairn_key.py")) {
    Invoke-WebRequest -Uri "$Url/$n" -OutFile (Join-Path $Dir $n) -UseBasicParsing `
        -Headers @{ "User-Agent" = "Cairn-Hook/1.0" }
}

$argv = @($Target, "install", "--url", $Url)
if ($env:CAIRN_HOME) { $argv += @("--home", $env:CAIRN_HOME) }
if ($env:CAIRN_HARNESS) { $argv += @("--harness", $env:CAIRN_HARNESS) }

& $py @argv


}
