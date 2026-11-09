# setup-windows.ps1 - install the finance-api dev toolchain on Windows 11.
# Idempotent: tools that are already installed are skipped.
# Does NOT install WSL (needs a restart) and does NOT sign in to GitHub;
# it only prints what to do for those. See docs/SETUP.md.
#
# Run in PowerShell (Administrator):
#   Set-ExecutionPolicy -Scope Process Bypass -Force
#   & .\scripts\setup-windows.ps1

$ErrorActionPreference = 'Continue'
$RequiredGo = [version]'1.27.1'
$RepoDir = 'D:\finance-api'
$results = [ordered]@{}

function Write-Step($msg) { Write-Host "`n==> $msg" -ForegroundColor Cyan }
function Set-Result($name, $status, $note) {
    $results[$name] = "[$status] $note"
    $color = @{ OK = 'Green'; SKIP = 'Green'; TODO = 'Yellow'; FAIL = 'Red' }[$status]
    Write-Host "  [$status] $name - $note" -ForegroundColor $color
}
function Update-SessionPath {
    $env:Path = [Environment]::GetEnvironmentVariable('Path', 'Machine') + ';' +
                [Environment]::GetEnvironmentVariable('Path', 'User')
}
function Test-Cmd($name) { [bool](Get-Command $name -ErrorAction SilentlyContinue) }

function Install-WingetPackage($name, $cmd, $id) {
    Write-Step $name
    if (Test-Cmd $cmd) { Set-Result $name 'SKIP' 'already installed'; return }
    winget install --id $id --exact --source winget
    Update-SessionPath
    if (Test-Cmd $cmd) { Set-Result $name 'OK' "installed ($id)" }
    else { Set-Result $name 'FAIL' "winget install $id failed or needs a new terminal" }
}

# --- Pre-checks -------------------------------------------------------------
Write-Step 'Pre-checks'
$isAdmin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole(
    [Security.Principal.WindowsBuiltInRole]::Administrator)
if (-not $isAdmin) { Write-Host '  Not running as Administrator: some installers may fail or prompt UAC.' -ForegroundColor Yellow }
if (-not (Test-Cmd 'winget')) {
    Write-Host '  winget not found. Install "App Installer" from Microsoft Store, then re-run.' -ForegroundColor Red
    exit 1
}

# --- Tools ------------------------------------------------------------------
Install-WingetPackage 'Git'     'git'  'Git.Git'
Install-WingetPackage 'Go'      'go'   'GoLang.Go'
Install-WingetPackage 'VS Code' 'code' 'Microsoft.VisualStudioCode'

# Go version check
if (Test-Cmd 'go') {
    $raw = (go version) -replace '^go version go([0-9.]+).*$', '$1'
    try {
        if ([version]$raw -lt $RequiredGo) {
            Set-Result 'Go version' 'TODO' "go $raw < $RequiredGo; run: winget upgrade --id GoLang.Go --exact"
        } else { Set-Result 'Go version' 'OK' "go $raw" }
    } catch { Set-Result 'Go version' 'TODO' "could not parse '$raw', check with: go version" }
}

# VS Code Go extension + gopls
Write-Step 'VS Code Go extension'
if (Test-Cmd 'code') {
    if ((code --list-extensions) -contains 'golang.go') { Set-Result 'golang.go' 'SKIP' 'already installed' }
    else { code --install-extension golang.go | Out-Null; Set-Result 'golang.go' 'OK' 'installed' }
} else { Set-Result 'golang.go' 'TODO' 'VS Code not on PATH yet; open a new terminal and re-run' }

Write-Step 'gopls'
if (Test-Cmd 'go') {
    $gopls = Join-Path (go env GOPATH) 'bin\gopls.exe'
    if (Test-Path $gopls) { Set-Result 'gopls' 'SKIP' 'already installed' }
    else {
        go install golang.org/x/tools/gopls@latest
        if (Test-Path $gopls) { Set-Result 'gopls' 'OK' 'installed' } else { Set-Result 'gopls' 'FAIL' 'go install failed' }
    }
}

# --- WSL2 (manual) ----------------------------------------------------------
Write-Step 'WSL2'
wsl --status *> $null
if ($LASTEXITCODE -eq 0) { Set-Result 'WSL2' 'OK' 'available' }
else { Set-Result 'WSL2' 'TODO' 'run "wsl --install" as Administrator, then RESTART the PC' }

# --- Docker Desktop ---------------------------------------------------------
Write-Step 'Docker Desktop'
$dockerPaths = @(
    "$env:LOCALAPPDATA\Programs\DockerDesktop\Docker Desktop.exe",
    "$env:ProgramFiles\Docker\Docker\Docker Desktop.exe"
)
if ((Test-Cmd 'docker') -or ($dockerPaths | Where-Object { Test-Path $_ })) {
    Set-Result 'Docker Desktop' 'SKIP' 'already installed'
} else {
    winget install --id Docker.DockerDesktop --exact --source winget
    Update-SessionPath
    if ((Test-Cmd 'docker') -or ($dockerPaths | Where-Object { Test-Path $_ })) {
        Set-Result 'Docker Desktop' 'OK' 'installed; restart PC, open Docker Desktop, accept the agreement'
    } else { Set-Result 'Docker Desktop' 'FAIL' 'winget install Docker.DockerDesktop failed' }
}

# --- Repo drive filesystem (safe.directory) ---------------------------------
Write-Step "Filesystem of $($RepoDir.Substring(0,2))"
$vol = Get-Volume -DriveLetter $RepoDir[0] -ErrorAction SilentlyContinue
if (-not $vol) { Set-Result 'Repo drive' 'TODO' "drive $($RepoDir[0]): not found; pick another clone folder" }
elseif ($vol.FileSystem -in 'NTFS', 'ReFS') { Set-Result 'Repo drive' 'OK' "$($vol.FileSystem), no safe.directory needed" }
else {
    Set-Result 'Repo drive' 'TODO' ("$($vol.FileSystem) does not record ownership; after cloning run: " +
        "git config --global --add safe.directory $($RepoDir -replace '\\','/')")
}

# --- Summary ----------------------------------------------------------------
Write-Host "`n================ Summary ================" -ForegroundColor Cyan
$results.GetEnumerator() | ForEach-Object { Write-Host ('{0,-16} {1}' -f $_.Key, $_.Value) }
Write-Host @"

Next (manual, see docs/SETUP.md):
  1. If WSL2 is TODO: wsl --install, then RESTART.
  2. Open Docker Desktop, accept the agreement, wait for 'Engine running'.
  3. In a NEW terminal: docker version ; docker compose version
  4. git clone https://vinhnguyenbese-dev@github.com/vinhnguyenbese-dev/finance-api.git $RepoDir
     (sign in as vinhnguyenbese-dev in the Git Credential Manager window)
  5. cd $RepoDir ; git config user.email "vinhnguyenbe.se@gmail.com"
  6. go mod download ; go build ./...
"@
