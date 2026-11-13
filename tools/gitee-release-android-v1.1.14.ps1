# One-shot: create Gitee Release android-v1.1.14 (tag already pushed). Asset upload uses gitee-release-upload.ps1.
# Token: env var GITEE_TOKEN (session env, never stored in repo). Body/name read as UTF-8 to avoid PS5.1 GBK mojibake.
$ErrorActionPreference = "Stop"
$repoRoot = Split-Path -Parent $PSScriptRoot
Set-Location $repoRoot

$tk = $env:GITEE_TOKEN; if (-not $tk) { throw "GITEE_TOKEN env var not set" }
$notes = [System.IO.File]::ReadAllText("$repoRoot\dist\release-notes-android-v1.1.14.md", [System.Text.Encoding]::UTF8)
$name = [System.IO.File]::ReadAllText("$repoRoot\dist\release-name-android-v1.1.14.txt", [System.Text.Encoding]::UTF8).Trim()

$body = @{
    access_token    = $tk
    tag_name        = "android-v1.1.14"
    name            = $name
    body            = $notes
    target_commitish = "main"
} | ConvertTo-Json

$bodyFile = Join-Path $env:TEMP "gitee-release-body.json"
[System.IO.File]::WriteAllText($bodyFile, $body, (New-Object System.Text.UTF8Encoding($false)))

Write-Host "=== create Gitee release android-v1.1.14 ===" -ForegroundColor Cyan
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
