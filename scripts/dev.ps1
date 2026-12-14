# ANDIAMO Windows Startup Script (equivalent to `make dev`)
$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
Set-Location $Root

if (-not (Test-Path ".env")) {
  Copy-Item ".env.example" ".env"
  Write-Host "Created .env from .env.example"
}

Write-Host "Starting ANDIAMO Backend on http://localhost:8080 ..."
Start-Process -FilePath "go" -ArgumentList "run", "./cmd/api" -WorkingDirectory "$Root\backend" -NoNewWindow

Write-Host "Starting ANDIAMO Frontends (5173-5176)..."
pnpm --parallel --filter "./web-*" dev
