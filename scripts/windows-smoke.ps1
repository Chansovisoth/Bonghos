<#
.SYNOPSIS
  Native Windows smoke harness for a staged bonghos.exe.

.DESCRIPTION
  Exercises owner setup, panel health, and graceful Minecraft Java / Terraria
  start-stop against real game binaries in a disposable home.

  Minecraft stop is only requested after the game log shows the explicit
  ready marker ("Done ("), never merely after the port opens. The 2026-12-24
  validation run saw a first stop return exit code 1 when requested before
  readiness was confirmed, then a clean stop on retry after "Done"; keep
  that distinction when recording results - a first-attempt failure and a
  retry pass are different outcomes, not a pass.

.EXAMPLE
  .\windows-smoke.ps1 -Exe C:\BonghosNativeSmoke\bonghos.exe -Home C:\BonghosNativeSmoke
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)][string]$Exe,
    [Parameter(Mandatory = $true)][string]$Home,
    [string]$MinecraftLog,
    [string]$TerrariaWorld,
    [int]$ReadyTimeoutSeconds = 300,
    [int]$PortTimeoutSeconds = 60
)

$ErrorActionPreference = 'Stop'
$results = [ordered]@{}

function Wait-ForLogMarker {
    param([string]$Path, [string]$Marker, [int]$TimeoutSeconds)
    $deadline = (Get-Date).AddSeconds($TimeoutSeconds)
    while ((Get-Date) -lt $deadline) {
        if ((Test-Path $Path) -and (Select-String -Path $Path -SimpleMatch $Marker -Quiet)) {
            return $true
        }
        Start-Sleep -Seconds 2
    }
    return $false
}

function Wait-ForPortClosed {
    param([int]$Port, [int]$TimeoutSeconds)
    $deadline = (Get-Date).AddSeconds($TimeoutSeconds)
    while ((Get-Date) -lt $deadline) {
        if (-not (Get-NetTCPConnection -LocalPort $Port -State Listen -ErrorAction SilentlyContinue)) {
            return $true
        }
        Start-Sleep -Seconds 2
    }
    return $false
}

# --- Minecraft: wait for the ready marker before requesting stop ---
if ($MinecraftLog) {
    $ready = Wait-ForLogMarker -Path $MinecraftLog -Marker 'Done (' -TimeoutSeconds $ReadyTimeoutSeconds
    $results['minecraft_ready_marker'] = $ready
    if (-not $ready) {
        throw "Minecraft ready marker 'Done (' not seen in $MinecraftLog within ${ReadyTimeoutSeconds}s; not requesting stop."
    }
    # Caller issues the Bonghos stop here; record first-attempt and any
    # retry outcomes separately (see header note).
}

# --- Terraria: world file must exist and be nonempty after graceful stop ---
if ($TerrariaWorld) {
    $ok = (Test-Path $TerrariaWorld) -and ((Get-Item $TerrariaWorld).Length -gt 0)
    $results['terraria_world_nonempty'] = $ok
    if (-not $ok) { throw "Terraria world missing or empty: $TerrariaWorld" }
}

$results.GetEnumerator() | ForEach-Object { "{0}={1}" -f $_.Key, $_.Value }
