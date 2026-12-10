<#
.SYNOPSIS
  Sets up (or refreshes) the demo ERP workspace: schema, seed data, app 100,
  permission groups and the users admin and viewer.

.DESCRIPTION
  Re-runnable. Steps:
    1. apx migrate
    2. apx workspace create <ws>                (skipped when it exists)
    3. psql demo/schema.sql + demo/seed.sql as the workspace role
       (SET ROLE ws_<ws>). schema.sql DROPS and recreates the demo tables,
       so every run resets the demo data to the seed.
    4. apx import <ws> demo/app
    5. groups: admins (all demo keys), viewers (Order_View)
    6. users admin (admins) and viewer (viewers). A missing user is created
       with the password from APX_DEMO_ADMIN_PASSWORD / APX_DEMO_VIEWER_PASSWORD
       (prompted for when unset and interactive). An existing user keeps its
       password; only its group membership is ensured.

  Needs APX_ADMIN_DSN, APX_GATEWAY_PASSWORD and APX_WORKSPACE_SECRET (as for
  `apx serve`). When APX_ADMIN_DSN is unset and apx.local.env.ps1 exists in
  the repository root, that file is dot-sourced first.
  psql comes from $env:PSQL, then PATH, then the PostgreSQL 17 default path.

.EXAMPLE
  . .\apx.local.env.ps1
  $env:APX_DEMO_VIEWER_PASSWORD = '...'
  .\scripts\demo-setup.ps1
#>
[CmdletBinding()]
param(
    [ValidatePattern('^[a-z][a-z0-9_]{1,30}$')]
    [string]$Workspace = 'demo',
    # Use the existing apx.exe in the repository root instead of building it.
    [switch]$NoBuild
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

if (-not $env:APX_ADMIN_DSN -and (Test-Path (Join-Path $root 'apx.local.env.ps1'))) {
    . (Join-Path $root 'apx.local.env.ps1')
}
foreach ($v in 'APX_ADMIN_DSN', 'APX_GATEWAY_PASSWORD') {
    if (-not (Get-Item "env:$v" -ErrorAction SilentlyContinue)) { throw "$v must be set" }
}

# Runs a native program; throws on a non-zero exit code.
function Invoke-Native {
    param([string]$Exe, [string[]]$Arguments, [string]$What)
    & $Exe @Arguments
    if ($LASTEXITCODE -ne 0) { throw "$What failed (exit code $LASTEXITCODE)" }
}

# --- tools -------------------------------------------------------------------
$psql = $env:PSQL
if (-not $psql) {
    $cmd = Get-Command psql -ErrorAction SilentlyContinue
    $psql = if ($cmd) { $cmd.Source } else { 'C:/Program Files/PostgreSQL/17/bin/psql.exe' }
}
if (-not (Test-Path $psql)) { throw "psql not found at $psql (set `$env:PSQL)" }

$apx = Join-Path $root 'apx.exe'
if (-not $NoBuild) {
    Write-Host '==> go build ./cmd/apx'
    Invoke-Native go @('build', '-o', $apx, './cmd/apx') 'go build'
}
if (-not (Test-Path $apx)) { throw "apx.exe not found at $apx (run without -NoBuild)" }

# Runs one query as the admin and returns its unaligned, tuples-only output.
function Invoke-Query([string]$Sql) {
    $out = & $psql $env:APX_ADMIN_DSN -X -q -At -v ON_ERROR_STOP=1 -c $Sql
    if ($LASTEXITCODE -ne 0) { throw "psql failed: $Sql" }
    return ($out | Out-String).Trim()
}

$schema = "ws_$Workspace"

# --- 1. migrate ----------------------------------------------------------------
Write-Host '==> apx migrate'
Invoke-Native $apx @('migrate') 'apx migrate'

# --- 2. workspace ---------------------------------------------------------------
if ((Invoke-Query "select count(*) from apx.workspace where name = '$Workspace'") -eq '0') {
    Write-Host "==> apx workspace create $Workspace"
    Invoke-Native $apx @('workspace', 'create', $Workspace) 'apx workspace create'
} else {
    Write-Host "==> workspace $Workspace exists"
}

# --- 3. schema + seed (as the workspace role, one transaction) ------------------
Write-Host "==> demo/schema.sql + demo/seed.sql into $schema"
Invoke-Native $psql @($env:APX_ADMIN_DSN, '-X', '-q', '-v', 'ON_ERROR_STOP=1', '--single-transaction',
    '-c', 'set client_min_messages = warning',
    '-c', "set role $schema",
    '-c', "set search_path = $schema, apx_api",
    '-f', (Join-Path $root 'demo/schema.sql'),
    '-f', (Join-Path $root 'demo/seed.sql')) 'psql schema/seed'

# --- 4. app ----------------------------------------------------------------------
Write-Host '==> apx import'
Invoke-Native $apx @('import', $Workspace, (Join-Path $root 'demo/app')) 'apx import'

# --- 5. groups -------------------------------------------------------------------
Write-Host '==> groups admins, viewers'
Invoke-Native $apx @('group', 'grant', $Workspace, 'admins',
    'Order_View', 'Order_Edit', 'Order_UpdateStatus', 'CostPrice_View') 'apx group grant admins'
Invoke-Native $apx @('group', 'grant', $Workspace, 'viewers', 'Order_View') 'apx group grant viewers'

# --- 6. users --------------------------------------------------------------------
function Get-Password([string]$EnvName, [string]$User) {
    $pw = [Environment]::GetEnvironmentVariable($EnvName)
    if ($pw) { return $pw }
    $nonInteractive = -not [Environment]::UserInteractive -or
        ([Environment]::GetCommandLineArgs() | Where-Object { $_ -like '-NonI*' })
    if ($nonInteractive) { throw "$EnvName must be set to create user $User" }
    $secure = Read-Host -AsSecureString "Password for new user $User"
    $bstr = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($secure)
    try { $pw = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($bstr) }
    finally { [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($bstr) }
    if (-not $pw) { throw "empty password for $User" }
    return $pw
}

foreach ($u in @(
        @{ Name = 'admin'; Group = 'admins'; Env = 'APX_DEMO_ADMIN_PASSWORD' },
        @{ Name = 'viewer'; Group = 'viewers'; Env = 'APX_DEMO_VIEWER_PASSWORD' })) {
    $exists = Invoke-Query ("select count(*) from apx.app_user u join apx.workspace w on w.id = u.workspace_id " +
        "where w.name = '$Workspace' and lower(u.username) = lower('$($u.Name)')")
    if ($exists -eq '0') {
        Write-Host "==> apx user add $Workspace $($u.Name) $($u.Group)"
        $pw = Get-Password $u.Env $u.Name
        # UTF-8 without BOM on the pipe; apx also strips a BOM and CR/LF.
        $saved = $OutputEncoding
        $OutputEncoding = New-Object System.Text.UTF8Encoding $false
        try { $pw | & $apx user add $Workspace $u.Name $u.Group }
        finally { $OutputEncoding = $saved }
        if ($LASTEXITCODE -ne 0) { throw "apx user add $($u.Name) failed" }
    } else {
        Write-Host "==> user $($u.Name) exists (password unchanged); ensuring group $($u.Group)"
        Invoke-Query ("insert into apx.group_member(group_id, user_id) " +
            "select g.id, u.id from apx.user_group g join apx.app_user u on u.workspace_id = g.workspace_id " +
            "join apx.workspace w on w.id = g.workspace_id " +
            "where w.name = '$Workspace' and g.name = '$($u.Group)' and lower(u.username) = lower('$($u.Name)') " +
            "on conflict do nothing") | Out-Null
    }
}

Write-Host ''
Write-Host "Demo ready: workspace '$Workspace', app 100. Run:  .\apx.exe dev $Workspace demo/app"
