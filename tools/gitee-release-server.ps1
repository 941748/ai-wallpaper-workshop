# Create a Gitee Release for cloud-server deployments (notes only, no binary asset).
# Usage:
#   $env:GITEE_TOKEN = "<token>"   # session env, never stored in repo
#   powershell -ExecutionPolicy Bypass -File tools\gitee-release-server.ps1 `
#       -Tag server-1.2.18 -Name "云服务版 1.2.18 · ..." -NotesFile dist\release-notes-server-1.2.18.md
# Prerequisite: tag already pushed to Gitee (git push <gitee-url> <tag>).
param(
    [Parameter(Mandatory = $true)][string]$Tag,
    [Parameter(Mandatory = $true)][string]$Name,
    [Parameter(Mandatory = $true)][string]$NotesFile
)
$ErrorActionPreference = "Stop"
$repoRoot = Split-Path -Parent $PSScriptRoot
Set-Location $repoRoot

$tk = $env:GITEE_TOKEN; if (-not $tk) { throw "GITEE_TOKEN env var not set" }
$notes = [System.IO.File]::ReadAllText($NotesFile, [System.Text.Encoding]::UTF8)

$body = @{
    access_token     = $tk
    tag_name         = $Tag
    name             = $Name
    body             = $notes
    target_commitish = "main"
} | ConvertTo-Json

$bodyFile = Join-Path $env:TEMP "gitee-release-body.json"
[System.IO.File]::WriteAllText($bodyFile, $body, (New-Object System.Text.UTF8Encoding($false)))

Write-Host "=== create Gitee release $Tag ===" -ForegroundColor Cyan
$respFile = Join-Path $env:TEMP "gitee-release-resp.json"
curl.exe -sS -X POST "https://gitee.com/api/v5/repos/QQ941748/ai-wallpaper-workshop/releases" `
    -H "Content-Type: application/json" `
    --connect-timeout 20 --max-time 120 `
    --data-binary "@$bodyFile" `
    -o $respFile -w "HTTP=%{http_code}`n"

$resp = [System.IO.File]::ReadAllText($respFile, [System.Text.Encoding]::UTF8)
if ($resp -match '"id":\s*(\d+)') {
    Write-Host "release id: $($Matches[1])" -ForegroundColor Green
} else {
    Write-Host "[error] release creation failed:" -ForegroundColor Red
    Write-Host $resp.Substring(0, [Math]::Min(500, $resp.Length))
    exit 1
}
Remove-Item $bodyFile, $respFile -ErrorAction SilentlyContinue
Write-Host "=== done ===" -ForegroundColor Cyan
