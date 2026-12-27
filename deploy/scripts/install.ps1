#Requires -Version 5.1
#
# VPN Hub — установщик для Windows (Docker Desktop с бэкендом WSL2).
#
#   Локально попробовать:   irm https://raw.githubusercontent.com/AlexeyShalaev/vpn-hub/master/deploy/scripts/install.ps1 | iex
#   С параметрами:          скачайте и запустите с флагами:
#                irm ...install.ps1 -OutFile install.ps1
#                powershell -ExecutionPolicy Bypass -File .\install.ps1 -Domain vpn.example.com
#
# Профили и флаги зеркалят install.sh: -Domain (HTTPS через Caddy), -Lan (0.0.0.0 без TLS),
# по умолчанию — только localhost. Повторный запуск С ФЛАГАМИ меняет конфигурацию
# существующей установки; секреты не трогаются. Каждый параметр имеет env-эквивалент
# (INSTALL_DIR, VPNHUB_REF, VPNHUB_TAG, VPNHUB_DOMAIN, VPNHUB_LAN, DATABASE_URL,
# VPNHUB_MASTER_KEY, VPNHUB_BASE_URL, VPNHUB_HTTP_ADDR, VPNHUB_NO_PULL, VPNHUB_DRY_RUN) —
# env учитывается только при НОВОЙ установке.
[CmdletBinding()]
param(
  [string]$InstallDir = $(if ($env:INSTALL_DIR) { $env:INSTALL_DIR } else { Join-Path $env:USERPROFILE 'vpn-hub' }),
  [string]$Ref        = $(if ($env:VPNHUB_REF) { $env:VPNHUB_REF } else { 'master' }),
  [string]$Tag        = $(if ($env:VPNHUB_TAG) { $env:VPNHUB_TAG } else { 'latest' }),
  # Профили (взаимоисключающие): -Domain / -Lan / -LocalOnly (по умолчанию — localhost)
  [string]$Domain     = $(if ($env:VPNHUB_DOMAIN) { $env:VPNHUB_DOMAIN } else { '' }),
  [switch]$Lan        = [bool]($env:VPNHUB_LAN -and $env:VPNHUB_LAN -ne '0'),
  [switch]$LocalOnly,
  [string]$ExternalDb = $(if ($env:DATABASE_URL) { $env:DATABASE_URL } else { '' }),
  [string]$MasterKey  = $(if ($env:VPNHUB_MASTER_KEY) { $env:VPNHUB_MASTER_KEY } else { '' }),
  [string]$AdminPhone    = $(if ($env:VPNHUB_ADMIN_PHONE) { $env:VPNHUB_ADMIN_PHONE } else { '' }),
  [string]$AdminPassword = $(if ($env:VPNHUB_ADMIN_PASSWORD) { $env:VPNHUB_ADMIN_PASSWORD } else { '' }),
  [string]$BaseUrl    = $(if ($env:VPNHUB_BASE_URL) { $env:VPNHUB_BASE_URL } else { '' }),
  [string]$HttpAddr   = $(if ($env:VPNHUB_HTTP_ADDR) { $env:VPNHUB_HTTP_ADDR } else { '' }),
  # Язык сообщений: ru или en, по умолчанию как у системы
  [string]$Lang       = $(if ($env:VPNHUB_LANG) { $env:VPNHUB_LANG } else { (Get-UICulture).Name }),
  [switch]$NoPull     = [bool]($env:VPNHUB_NO_PULL -and $env:VPNHUB_NO_PULL -ne '0'),
  # Показать шаги без запуска (проверка/CI): не требует запущенного Docker.
  [switch]$DryRun     = [bool]($env:VPNHUB_DRY_RUN -and $env:VPNHUB_DRY_RUN -ne '0')
)
Set-StrictMode -Version 3.0
$ErrorActionPreference = 'Stop'

$Repo = 'AlexeyShalaev/vpn-hub'

function L { param([string]$ru, [string]$en) if ($Lang -like 'ru*') { $ru } else { $en } }
function Write-Info { param($m) Write-Host "[ .. ] $m" -ForegroundColor Cyan }
function Write-Ok   { param($m) Write-Host "[ ok ] $m" -ForegroundColor Green }
function Write-Warn2 { param($m) Write-Host "[warn] $m" -ForegroundColor Yellow }
function Write-Skip { param($m) Write-Host "[dry ] $m" -ForegroundColor DarkGray }
function Die {
  param($m)
  Write-Host "[fail] $m" -ForegroundColor Red
  # exit под `irm | iex` закрыл бы всю консоль пользователя — там бросаем terminating error
  if ($PSCommandPath) { exit 1 } else { throw $m }
}

# ── валидация ввода (до каких-либо изменений) ────────────────────────────────
$profilesChosen = @()
if ($Domain)    { $profilesChosen += 'domain' }
if ($Lan)       { $profilesChosen += 'lan' }
if ($LocalOnly) { $profilesChosen += 'local' }
if ($profilesChosen.Count -gt 1) { Die (L 'профили -Domain/-Lan/-LocalOnly взаимоисключающие' '-Domain, -Lan and -LocalOnly exclude each other') }

$ProfileName = 'local'
if ($Domain) { $ProfileName = 'domain' } elseif ($Lan) { $ProfileName = 'lan' }

if ($Domain) {
  $orig = $Domain
  $Domain = $Domain -replace '^https?://', '' -replace '/.*$', ''
  $Domain = $Domain.ToLowerInvariant()
  if ($Domain -ne $orig) { Write-Warn2 (L "домен нормализован: «$orig» → «$Domain»" "the domain was cleaned up: $orig → $Domain") }
  if ($Domain -eq 'vpn.example.com') { Die (L 'vpn.example.com — пример из документации; укажите ВАШ домен: -Domain vpn.mydomain.com' 'vpn.example.com is the example from the documentation; give YOUR domain: -Domain vpn.mydomain.com') }
  if ($Domain -notmatch '^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$') {
    Die (L "«$Domain» не похоже на домен (вид vpn.mydomain.com; кириллический — в punycode: xn--…)" "$Domain does not look like a domain (like vpn.mydomain.com; other alphabets in punycode: xn--…)")
  }
}

if ($ExternalDb) {
  if ($ExternalDb -match '^postgres(ql)?://') {
    $ExternalDb = $ExternalDb -replace '^postgres(ql)?://', 'postgresql+asyncpg://'
    Write-Warn2 (L 'драйвер DSN переписан на postgresql+asyncpg:// (обязателен для панели)' 'the driver of the DSN was changed to postgresql+asyncpg:// (the panel needs it)')
  }
  if ($ExternalDb -notmatch '^postgresql\+asyncpg://') { Die (L 'DSN внешней БД: postgresql+asyncpg://user:pass@host:5432/db' 'the DSN of an external database looks like postgresql+asyncpg://user:pass@host:5432/db') }
  if ($ExternalDb -match '\s') { Die (L 'DSN содержит пробел — спецсимволы пароля URL-кодируйте (@ → %40, пробел → %20)' 'the DSN contains a space; encode special characters of the password (@ → %40, space → %20)') }
  if ($ExternalDb -notmatch 'ssl=' -and $ExternalDb -notmatch '@(localhost|127\.0\.0\.1|host\.docker\.internal)') {
    Write-Warn2 (L 'в DSN нет ssl= — managed-БД обычно требуют ?ssl=require' 'the DSN has no ssl=, and managed databases usually need ?ssl=require')
  }
}

if (($AdminPhone -and -not $AdminPassword) -or ($AdminPassword -and -not $AdminPhone)) {
  Die (L '-AdminPhone и -AdminPassword работают только ПАРОЙ (иначе setup-экран скроется, а админ не создастся)' '-AdminPhone and -AdminPassword work only TOGETHER (otherwise the setup screen is hidden and there is no administrator)')
}
if ($AdminPhone -and ("$AdminPhone$AdminPassword" -match '[\s"'']')) {
  Die (L 'телефон/пароль админа не должны содержать пробелов и кавычек (сложный пароль задайте на setup-экране)' 'the phone and the password of the administrator must not contain spaces or quotes (set a complex password on the setup screen)')
}
if ($AdminPassword -and $AdminPassword.Length -lt 8) { Die (L 'пароль администратора: минимум 8 символов' 'the password of the administrator needs at least 8 characters') }
if ($MasterKey) {
  if ($MasterKey -match '[\s"''$]') { Die (L 'мастер-ключ не должен содержать пробелов, кавычек и $' 'the master key must not contain spaces, quotes or $') }
  if ($MasterKey.Length -lt 8) { Die (L 'мастер-ключ: минимум 8 символов (рекомендуется openssl rand -hex 32)' 'the master key needs at least 8 characters (openssl rand -hex 32 is recommended)') }
  if ($MasterKey.Length -lt 32) { Write-Warn2 (L 'мастер-ключ короче 32 символов — для нового ключа лучше 64 hex-символа' 'the master key is shorter than 32 characters; for a new one 64 hex digits are better') }
}
if ($HttpAddr -and $HttpAddr -notmatch ':[0-9]+$') { Die (L '-HttpAddr ожидает вид host:port, например 127.0.0.1:8000' '-HttpAddr expects host:port, for example 127.0.0.1:8000') }

# ── prerequisites ─────────────────────────────────────────────────────────────
# try/catch вокруг native-команд не работает (ненулевой exit code не бросает
# исключение) — проверяем $LASTEXITCODE явно.
if ($DryRun) { Write-Info (L 'DRY-RUN: показываю шаги, ничего не запускаю (Docker не требуется)' 'DRY RUN: the steps are shown, nothing is started (Docker is not needed)') }
if (-not $DryRun) {
  if (-not (Get-Command docker -ErrorAction SilentlyContinue)) {
    Die (L 'Docker не найден. Установите Docker Desktop (бэкенд WSL2): https://docs.docker.com/desktop/install/windows-install/' 'Docker was not found. Install Docker Desktop (with WSL2): https://docs.docker.com/desktop/install/windows-install/')
  }
  docker info *> $null
  if ($LASTEXITCODE) { Die (L 'демон Docker недоступен — запустите Docker Desktop' 'the Docker daemon does not answer; start Docker Desktop') }
  docker compose version *> $null
  if ($LASTEXITCODE) { Die (L 'нет плагина Docker Compose v2 — обновите Docker Desktop' 'the Docker Compose v2 plugin is missing; update Docker Desktop') }
  Write-Ok (L 'Docker и Compose на месте' 'Docker and Compose are here')
} else {
  Write-Skip (L 'проверки Docker пропущены (dry-run)' 'the checks of Docker are skipped (dry run)')
}

# ── crypto-secret (аналог openssl rand -hex 32) ──────────────────────────────
function New-Secret {
  $bytes = New-Object 'System.Byte[]' 32
  [System.Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($bytes)
  ($bytes | ForEach-Object { $_.ToString('x2') }) -join ''
}

# $ → $$ — иначе docker compose интерполирует значение при чтении .env
function ConvertTo-EnvValue { param([string]$v) $v -replace '\$', '$$$$' }

function Get-PublicIP {
  foreach ($svc in 'https://icanhazip.com', 'https://api.ipify.org', 'https://checkip.amazonaws.com') {
    try {
      $ip = (Invoke-RestMethod -UseBasicParsing -Uri $svc -TimeoutSec 5).ToString().Trim()
      if ($ip -match '^\d{1,3}(\.\d{1,3}){3}$') { return $ip }
    } catch { }
  }
  return ''
}

$EnvFile = Join-Path $InstallDir '.env'
$Fresh   = -not (Test-Path $EnvFile)

# .env читаем/пишем строго UTF-8 без BOM (Get-Content/Set-Content в WinPS 5.1 без BOM
# читают ANSI и портят не-ASCII — комментарии и значения)
function Read-EnvLines {
  if (Test-Path $EnvFile) { [System.IO.File]::ReadAllLines($EnvFile) } else { @() }
}

function Get-EnvKey { param([string]$Key)
  $line = Read-EnvLines | Where-Object { $_ -like "$Key=*" } | Select-Object -Last 1
  if ($line) { return $line.Substring($Key.Length + 1) } else { return '' }
}

$SecretKeyPattern = 'PASSWORD|_KEY|TOKEN|^DATABASE_URL$'
function Set-EnvKey { param([string]$Key, [string]$Value)
  $old = Get-EnvKey $Key
  if ($old -eq $Value) { return }
  # значения секретов не печатаем
  $newShown = if ($Key -match $SecretKeyPattern) { (L '(обновлено)' '(updated)') } else { $Value }
  $oldShown = if ($Key -match $SecretKeyPattern) { if ($old) { (L '(скрыто)' '(hidden)') } else { '' } } else { $old }
  if ($DryRun) { Write-Skip (L "записал бы в .env: $Key=$newShown" "would write to .env: $Key=$newShown"); return }
  $lines = @(Read-EnvLines | Where-Object { $_ -notlike "$Key=*" })
  $lines += "$Key=$Value"
  [System.IO.File]::WriteAllLines($EnvFile, $lines)
  if ($old) { Write-Ok "${Key}: $oldShown → $newShown" } else { Write-Ok "$Key = $newShown" }
}

# ── реконфигурация существующей установки: только явные параметры ────────────
$Explicit = $PSBoundParameters
$ProfileExplicit = $Explicit.ContainsKey('Domain') -or $Explicit.ContainsKey('Lan') -or $Explicit.ContainsKey('LocalOnly')
if (-not $Fresh) {
  if ($Explicit.ContainsKey('MasterKey') -and $MasterKey -ne (Get-EnvKey 'VPNHUB_MASTER_KEY')) {
    Die (L 'мастер-ключ существующей установки не меняется. Для переноса используйте -MasterKey при чистой установке.' 'the master key of an existing installation cannot be changed. To move, use -MasterKey with a clean installation.')
  }
  if ($Explicit.ContainsKey('ExternalDb') -and -not (Get-EnvKey 'DATABASE_URL')) {
    Die (L 'смена БД у существующей установки не поддерживается: снимите .vhb-бэкап, поставьте заново с -ExternalDb и восстановитесь.' 'the database of an existing installation cannot be changed: make a .vhb backup, install again with -ExternalDb and restore it.')
  }
  if (-not $ProfileExplicit) {
    # профиль не меняем — восстанавливаем текущий из .env (env-переменные не считаются)
    if ((Get-EnvKey 'COMPOSE_FILE') -like '*caddy*') { $ProfileName = 'domain'; $Domain = Get-EnvKey 'VPNHUB_DOMAIN' }
    elseif ((Get-EnvKey 'VPNHUB_HTTP_ADDR') -like '0.0.0.0:*') { $ProfileName = 'lan' }
    else { $ProfileName = 'local' }
  }
  if ((Get-EnvKey 'DATABASE_URL') -and -not $Explicit.ContainsKey('ExternalDb')) { $ExternalDb = Get-EnvKey 'DATABASE_URL' }
}

# ── профиль → файлы и адреса ─────────────────────────────────────────────────
$MainCompose = if ($ExternalDb) { 'compose.external-db.yaml' } else { 'compose.yaml' }
# на Windows разделитель путей в COMPOSE_FILE — точка с запятой
$ComposeFiles = if ($ProfileName -eq 'domain') { "$MainCompose;caddy.compose.yaml" } else { $MainCompose }

switch ($ProfileName) {
  'domain' {
    if (-not $Domain) { Die (L 'профиль domain без домена: в .env есть Caddy-оверлей, но нет VPNHUB_DOMAIN — задайте -Domain vpn.mydomain.com' 'the domain profile has no domain: .env has the Caddy overlay but no VPNHUB_DOMAIN; give -Domain vpn.mydomain.com') }
    if (-not $Explicit.ContainsKey('BaseUrl'))  { $BaseUrl  = "https://$Domain" }
    if (-not $Explicit.ContainsKey('HttpAddr')) { $HttpAddr = '127.0.0.1:8000' }
  }
  'lan' {
    if (-not $Explicit.ContainsKey('HttpAddr')) { $HttpAddr = '0.0.0.0:8000' }
    if (-not $Explicit.ContainsKey('BaseUrl')) {
      $port = $HttpAddr.Split(':')[-1]
      $ip = if ($DryRun) { '' } else { Get-PublicIP }
      if ($ip) { $BaseUrl = "http://${ip}:$port" }
      else {
        $BaseUrl = "http://localhost:$port"
        if (-not $DryRun) { Write-Warn2 (L 'не удалось определить публичный IP — VPNHUB_BASE_URL укажет на localhost, поправьте при необходимости (-BaseUrl)' 'the public IP could not be found; VPNHUB_BASE_URL will point to localhost, change it if needed (-BaseUrl)') }
      }
    }
  }
  default {
    if (-not $Explicit.ContainsKey('HttpAddr') -and -not ($Fresh -and $HttpAddr)) { $HttpAddr = '127.0.0.1:8000' }
    if (-not $Explicit.ContainsKey('BaseUrl')  -and -not ($Fresh -and $BaseUrl))  { $BaseUrl = 'http://localhost:' + $HttpAddr.Split(':')[-1] }
  }
}

# ── файлы стека ───────────────────────────────────────────────────────────────
if (-not $DryRun) { New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null }
# VPNHUB_RAW_BASE — переопределение источника файлов (CI/локальная проверка)
$Raw = if ($env:VPNHUB_RAW_BASE) { $env:VPNHUB_RAW_BASE } else { "https://raw.githubusercontent.com/$Repo/$Ref/deploy/compose" }

function Get-StackFile { param([string]$Name)
  if ($DryRun) { Write-Skip (L "скачал бы $Raw/$Name → $InstallDir\$Name" "would download $Raw/$Name → $InstallDir\$Name"); return }
  try { Invoke-WebRequest -UseBasicParsing -Uri "$Raw/$Name" -OutFile (Join-Path $InstallDir $Name) }
  catch { Die (L "не удалось скачать $Raw/$Name (нет сети? опечатка в -Ref?)" "could not download $Raw/$Name (no network? a typo in -Ref?)") }
}

Write-Info (L "Скачиваю $MainCompose ($Ref)…" "Downloading $MainCompose ($Ref)…")
Get-StackFile $MainCompose
if ($ProfileName -eq 'domain') {
  Write-Info (L 'Скачиваю Caddy-оверлей (автоматический HTTPS)…' 'Downloading the Caddy overlay (automatic HTTPS)…')
  Get-StackFile 'caddy.compose.yaml'
  Get-StackFile 'Caddyfile'
}

# ── .env: новая установка или точечный upsert ─────────────────────────────────
if ($Fresh) {
  if ($DryRun) {
    Write-Skip (L "сгенерировал бы $EnvFile со свежими секретами: COMPOSE_FILE=$ComposeFiles, профиль $ProfileName" "would create $EnvFile with fresh secrets: COMPOSE_FILE=$ComposeFiles, profile $ProfileName")
  } else {
    $lines = @(
      (L '# Сгенерировано install.ps1. Секретно.' '# Created by install.ps1. Secret.')
      (L '# Изменить конфигурацию: повторный запуск install.ps1 с параметрами (-Domain/-Lan/-LocalOnly/-Tag ...).' '# To change the settings, run install.ps1 again with parameters (-Domain/-Lan/-LocalOnly/-Tag ...).')
      "COMPOSE_FILE=$ComposeFiles"
      "VPNHUB_MASTER_KEY=$(if ($MasterKey) { $MasterKey } else { New-Secret })"
    )
    if ($ExternalDb) { $lines += "DATABASE_URL=$(ConvertTo-EnvValue $ExternalDb)" }
    else             { $lines += "POSTGRES_PASSWORD=$(New-Secret)" }
    $lines += @(
      "VPNHUB_BASE_URL=$BaseUrl"
      "VPNHUB_HTTP_ADDR=$HttpAddr"
      "VPNHUB_TAG=$Tag"
      (L '# Токен доступа к /metrics (Prometheus): Authorization: Bearer <токен>.' '# Token for /metrics (Prometheus): Authorization: Bearer <token>.')
      "VPNHUB_METRICS_TOKEN=$(New-Secret)"
    )
    if ($Domain)     { $lines += "VPNHUB_DOMAIN=$Domain" }
    if ($AdminPhone) { $lines += "VPNHUB_ADMIN_PHONE=$AdminPhone"; $lines += "VPNHUB_ADMIN_PASSWORD=$(ConvertTo-EnvValue $AdminPassword)" }
    [System.IO.File]::WriteAllLines($EnvFile, $lines)
    # NTFS-эквивалент chmod 600: только текущий пользователь
    icacls $EnvFile /inheritance:r /grant:r "$($env:USERNAME):(R,W)" | Out-Null
    Write-Ok (L "Записал $EnvFile со свежими секретами (доступ только владельцу)" "Wrote $EnvFile with fresh secrets (only you can read it)")
  }
} else {
  # Миграция legacy: рукописный Caddy-оверлей без COMPOSE_FILE усыновляем как есть
  if (-not (Get-EnvKey 'COMPOSE_FILE') -and -not $ProfileExplicit -and (Test-Path (Join-Path $InstallDir 'caddy.compose.yaml'))) {
    $ComposeFiles = "$MainCompose;caddy.compose.yaml"
    Write-Info (L 'найден Caddy-оверлей без COMPOSE_FILE — закрепляю его в .env (обновления перестанут его терять)' 'found a Caddy overlay without COMPOSE_FILE; saving it to .env, so that updates no longer lose it')
  }
  Set-EnvKey 'COMPOSE_FILE' $ComposeFiles
  $changed = $false
  if ($ProfileExplicit) {
    Set-EnvKey 'VPNHUB_BASE_URL' $BaseUrl
    Set-EnvKey 'VPNHUB_HTTP_ADDR' $HttpAddr
    if ($ProfileName -eq 'domain') { Set-EnvKey 'VPNHUB_DOMAIN' $Domain }
    $changed = $true
  }
  if ($Explicit.ContainsKey('BaseUrl'))  { Set-EnvKey 'VPNHUB_BASE_URL' $BaseUrl;  $changed = $true }
  if ($Explicit.ContainsKey('HttpAddr')) { Set-EnvKey 'VPNHUB_HTTP_ADDR' $HttpAddr; $changed = $true }
  if ($Explicit.ContainsKey('Tag'))      { Set-EnvKey 'VPNHUB_TAG' $Tag; $changed = $true }
  # ротация реквизитов той же внешней БД (смена типа БД отсечена Die выше)
  if ($Explicit.ContainsKey('ExternalDb')) { Set-EnvKey 'DATABASE_URL' (ConvertTo-EnvValue $ExternalDb); $changed = $true }
  if ($Explicit.ContainsKey('AdminPhone')) {
    Set-EnvKey 'VPNHUB_ADMIN_PHONE' $AdminPhone
    Set-EnvKey 'VPNHUB_ADMIN_PASSWORD' (ConvertTo-EnvValue $AdminPassword)
    $changed = $true
  }
  if (-not $changed) { Write-Ok (L '.env уже существует — секреты и настройки сохранены (изменить: повторный запуск с параметрами)' '.env already exists, the secrets and settings are kept (to change them, run again with parameters)') }
}

# ── запуск ────────────────────────────────────────────────────────────────────
if ($DryRun) {
  Write-Skip (L 'поднял бы стек: docker compose --env-file .env pull; docker compose --env-file .env up -d --remove-orphans' 'would start: docker compose --env-file .env pull; docker compose --env-file .env up -d --remove-orphans')
} else {
  Push-Location $InstallDir
  try {
    if (-not $NoPull) {
      Write-Info (L 'Тяну образы…' 'Pulling the images…')
      docker compose --env-file .env pull
      if ($LASTEXITCODE) { Die (L 'docker compose pull завершился с ошибкой — см. вывод выше' 'docker compose pull has failed, see above') }
    }
    Write-Info (L 'Поднимаю стек…' 'Starting…')
    docker compose --env-file .env up -d --remove-orphans
    if ($LASTEXITCODE) { Die (L 'docker compose up завершился с ошибкой — см. вывод выше' 'docker compose up has failed, see above') }
  } finally { Pop-Location }
  Write-Ok (L 'Контейнеры запущены' 'The containers are running')
}

# ── ждём готовности панели ────────────────────────────────────────────────────
$addr = Get-EnvKey 'VPNHUB_HTTP_ADDR'; if (-not $addr) { $addr = $HttpAddr }
$port = $addr.Split(':')[-1]
$probeHost = $addr.Substring(0, $addr.LastIndexOf(':'))
if (-not $probeHost -or $probeHost -eq '0.0.0.0') { $probeHost = '127.0.0.1' }
$timeoutSec = if ($env:VPNHUB_HEALTH_TIMEOUT) { [int]$env:VPNHUB_HEALTH_TIMEOUT } else { 120 }
if (-not $DryRun -and $timeoutSec -gt 0) {
  Write-Info (L 'Жду готовности панели (миграции на первом старте занимают до минуты)…' 'Waiting for the panel (the first start takes up to a minute)…')
  $deadline = (Get-Date).AddSeconds($timeoutSec); $healthy = $false
  while ((Get-Date) -lt $deadline) {
    try {
      Invoke-WebRequest -UseBasicParsing -Uri "http://${probeHost}:$port/healthz" -TimeoutSec 3 | Out-Null
      $healthy = $true; break
    } catch { Start-Sleep -Seconds 3 }
  }
  if ($healthy) { Write-Ok (L 'Панель отвечает' 'The panel answers') }
  else {
    Write-Warn2 (L "панель не ответила за ${timeoutSec}s — контейнеры оставлены для диагностики" "the panel did not answer within ${timeoutSec}s; the containers are left running so that you can look")
    Die (L "логи:  cd $InstallDir; docker compose logs -f app" "logs:  cd $InstallDir; docker compose logs -f app")
  }
}

# ── финальный вывод ───────────────────────────────────────────────────────────
$finalUrl = Get-EnvKey 'VPNHUB_BASE_URL'; if (-not $finalUrl) { $finalUrl = $BaseUrl }
$finalTag = Get-EnvKey 'VPNHUB_TAG'; if (-not $finalTag) { $finalTag = $Tag }
Write-Host ''
if ($DryRun) { Write-Host (L "dry-run завершён — ничего не запущено (профиль: $ProfileName)." "The dry run is over, nothing was started (profile: $ProfileName).") -ForegroundColor Green }
else { Write-Host (L "VPN Hub установлен (профиль: $ProfileName)." "VPN Hub is installed (profile: $ProfileName).") -ForegroundColor Green }
Write-Host (L "  Каталог:  $InstallDir" "  Folder:   $InstallDir")
Write-Host (L "  Секреты:  $EnvFile" "  Secrets:  $EnvFile")
Write-Host (L "  Адрес:    $finalUrl" "  Address:  $finalUrl")
Write-Host ''
Write-Host (L '⚠ Мастер-ключ: скопируйте VPNHUB_MASTER_KEY из .env в менеджер паролей ПРЯМО СЕЙЧАС —' '⚠ The master key: copy VPNHUB_MASTER_KEY from .env to a password manager RIGHT NOW.') -ForegroundColor Yellow
Write-Host (L '  им зашифрованы SSH-доступы и бэкапы, потеря необратима.' '  It encrypts the SSH access and the backups, and nothing replaces a lost one.') -ForegroundColor Yellow
if ($ProfileName -eq 'domain') {
  Write-Host ''
  Write-Host (L "Дальше: A-запись $Domain → IP этой машины, откройте 80/443, затем https://$Domain" "Next: an A record $Domain → the IP of this machine, open 80/443, then https://$Domain")
} else {
  Write-Host ''
  Write-Host (L "Дальше: откройте $finalUrl — первичная настройка (создание администратора)." "Next: open $finalUrl and create the administrator.")
}
Write-Host ''
Write-Host (L "Управление (из ${InstallDir}): docker compose ps / logs -f app / down" "To manage it (in ${InstallDir}): docker compose ps / logs -f app / down")
# машиночитаемый итог — всегда последней строкой (в т.ч. в dry-run)
@{ url = $finalUrl; dir = $InstallDir; profile = $ProfileName; composeFiles = $ComposeFiles; tag = $finalTag } | ConvertTo-Json -Compress
