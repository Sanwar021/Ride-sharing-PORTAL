# ANDIAMO Windows Startup Script (equivalent to `make dev`)
$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
Set-Location $Root

if (-not (Test-Path ".env")) {
  Copy-Item ".env.example" ".env"
  Write-Host "Created .env from .env.example"
}

# Reuse a running local database or start the Compose database.
$database = [uri]((Get-Content .env | Where-Object { $_ -match '^DATABASE_URL=' }) -replace '^DATABASE_URL=','')
$socket = [Net.Sockets.TcpClient]::new()
try {
  $socket.Connect($database.Host, $database.Port)
} catch {
  docker compose up -d --wait postgres
  if ($LASTEXITCODE) { throw "Start PostgreSQL or Docker Desktop, then retry." }
} finally { $socket.Dispose() }

pnpm install --frozen-lockfile
if ($LASTEXITCODE) { throw "Dependency installation failed." }
go -C backend build -o bin/dev-api.exe ./cmd/api
if ($LASTEXITCODE) { throw "API build failed." }
$process = Start-Process -FilePath "$Root\backend\bin\dev-api.exe" -WorkingDirectory "$Root\backend" -WindowStyle Hidden -PassThru
try {
  for ($attempt=0; $attempt -lt 40; $attempt++) {
    if ($process.HasExited) { throw "API exited during startup." }
    try { $ready = Invoke-RestMethod http://127.0.0.1:8080/health -TimeoutSec 1 } catch { $ready = $null }
    if ($ready.data.service -eq "andiamo-api") { break }
    Start-Sleep -Milliseconds 500
  }
  if (!$ready.data.status) { throw "API did not become ready." }
  pnpm --parallel --filter "./web-*" dev --host 127.0.0.1
} finally {
  if (!$process.HasExited) { Stop-Process -InputObject $process }
}
