# AI Wallpaper Workshop - Dual-remote sync script
# Usage: powershell -ExecutionPolicy Bypass -File tools\sync.ps1
# Pushes current branch to Gitee (direct) and GitHub (direct only; frp proxy fallback removed
# 2026-11-27 per owner rule: frp use requires prior approval, recommend hotspot restart instead).
# Gitee token is read from %USERPROFILE%\.aiwallpaper\gitee.token (outside repo).

$ErrorActionPreference = "Stop"
$repoRoot = Split-Path -Parent (Split-Path -Parent $MyInvocation.MyCommand.Path)
Set-Location $repoRoot

Write-Host "=== Sync to Gitee + GitHub ===" -ForegroundColor Cyan

# ---------- 1) Gitee (direct; one-shot oauth2 URL, not stored in git config) ----------
$tokenFile = Join-Path $env:USERPROFILE ".aiwallpaper\gitee.token"
if (Test-Path $tokenFile) {
    $tk = (Get-Content $tokenFile -Raw).Trim()
    Write-Host "[1/2] Push Gitee..."
    git push "https://oauth2:$tk@gitee.com/QQ941748/ai-wallpaper-workshop.git" main
    Write-Host "  Gitee done" -ForegroundColor Green
} else {
    Write-Host "  [skip] token file not found: $tokenFile" -ForegroundColor Yellow
}

# ---------- 2) GitHub (direct first; fallback: frp proxy, auto start/stop) ----------
Write-Host "[2/2] Push GitHub..."
git push origin main
if ($LASTEXITCODE -eq 0) {
    Write-Host "  GitHub done (direct)" -ForegroundColor Green
} else {
    Write-Host "  direct push failed." -ForegroundColor Yellow
    Write-Host "  frp proxy fallback removed (stopped since 2026-11-09; use requires owner approval)." -ForegroundColor Yellow
    Write-Host "  Action: ask the owner to restart dial-up/hotspot, then re-run this script." -ForegroundColor Yellow
}

Write-Host "=== Sync finished ===" -ForegroundColor Cyan
