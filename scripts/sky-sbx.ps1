# Memasang sky-sbx di Windows, tanpa hak administrator:
#   irm https://runner.skyxserver.com/sky-sbx.ps1 | iex
& {
  $ErrorActionPreference = 'Stop'
  $ProgressPreference = 'SilentlyContinue' # tanpa ini unduhan di PowerShell 5.1 sangat lambat
  [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
  $server = 'https://runner.skyxserver.com' # diganti konsol yang menyajikan skrip ini
  $rel = 'https://github.com/UnknowUser0/sky-runner/releases/latest/download'
  if ($env:SKY_SBX_RELEASE) { $rel = $env:SKY_SBX_RELEASE }

  $arch = 'amd64'
  if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64' -or $env:PROCESSOR_ARCHITEW6432 -eq 'ARM64') { $arch = 'arm64' }
  $f = "sky-sbx-windows-$arch.exe"
  $dir = Join-Path $env:LOCALAPPDATA 'Programs\sky-sbx'
  $new = Join-Path $dir 'sky-sbx.exe.baru'
  $sums = Join-Path $dir 'SHA256SUMS'
  New-Item -ItemType Directory -Force $dir | Out-Null

  Write-Host "Mengunduh $f..."
  Invoke-WebRequest -UseBasicParsing "$rel/$f" -OutFile $new
  Invoke-WebRequest -UseBasicParsing "$rel/SHA256SUMS" -OutFile $sums
  $want = Get-Content $sums | Where-Object { ($_ -split '\s+\*?')[1] -eq $f } | ForEach-Object { ($_ -split '\s+')[0] }
  $got = (Get-FileHash -Algorithm SHA256 $new).Hash
  Remove-Item $sums
  if (-not $want -or $got -ne $want) { Remove-Item $new; throw "Checksum $f tidak cocok; coba lagi." }
  Move-Item -Force $new (Join-Path $dir 'sky-sbx.exe')

  $path = [Environment]::GetEnvironmentVariable('Path', 'User')
  if (($path -split ';') -notcontains $dir) {
    [Environment]::SetEnvironmentVariable('Path', (@($path, $dir) | Where-Object { $_ }) -join ';', 'User')
  }
  if (($env:Path -split ';') -notcontains $dir) { $env:Path += ";$dir" }

  if (-not (Get-Command ssh -ErrorAction SilentlyContinue)) { Write-Host 'Pasang juga OpenSSH Client dari Settings, Optional features.' }
  $login = 'sky-sbx login'
  if ($server -ne 'https://runner.skyxserver.com') { $login += " --server $server" }
  Write-Host "`nsky-sbx terpasang. Langkah berikutnya:`n  $login`n  sky-sbx list"
}
