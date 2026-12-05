<#
.SYNOPSIS
Installiert heddle-tui unter Windows (amd64 und arm64).

.DESCRIPTION
Holt das passende Release-Archiv von GitHub, prueft die SHA-256-Summe und legt
heddle-tui.exe atomar nach %LOCALAPPDATA%\Programs\heddle-tui. Danach ergaenzt
das Skript den Zielordner im PATH des Benutzers. Ein erneuter Lauf ist das
Update.

Beim Einzeiler (irm ... | iex) lassen sich die Optionen ueber
HEDDLE_TUI_INSTALL_VERSION, HEDDLE_TUI_INSTALL_DIR, HEDDLE_TUI_INSTALL_FROM_DIR
und HEDDLE_TUI_INSTALL_UNINSTALL setzen.

.PARAMETER Version
Release-Tag wie v0.1.0 (Standard: neuestes Release).

.PARAMETER Dir
Zielordner der Datei (Standard: %LOCALAPPDATA%\Programs\heddle-tui).

.PARAMETER FromDir
Offline installieren: Zip und checksums.txt aus diesem Ordner, ohne Netzwerk.

.PARAMETER Uninstall
Datei und PATH-Eintrag loeschen; die heddle-Daten bleiben.

.EXAMPLE
irm https://raw.githubusercontent.com/thilob97/heddle-tui/main/install.ps1 | iex

.EXAMPLE
& ([scriptblock]::Create((irm https://raw.githubusercontent.com/thilob97/heddle-tui/main/install.ps1))) -Version v0.1.0

.EXAMPLE
powershell -ExecutionPolicy Bypass -File .\install.ps1 -FromDir dist

.EXAMPLE
powershell -ExecutionPolicy Bypass -File .\install.ps1 -Uninstall
#>
[CmdletBinding()]
param(
    [string]$Version = '',
    [string]$Dir = '',
    [string]$FromDir = '',
    [switch]$Uninstall
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

# Umlaute als Escapes: Die Datei bleibt reines ASCII, damit PowerShell 5.1
# sie ohne BOM in jeder Codepage richtig liest.
$ae = [string][char]0x00E4
$oe = [string][char]0x00F6
$ue = [string][char]0x00FC
$ss = [string][char]0x00DF

$repo = 'thilob97/heddle-tui'
$releases = "https://github.com/$repo/releases"
$assetFile = 'heddle-tui.exe'

if ([string]::IsNullOrWhiteSpace($Version) -and
    -not [string]::IsNullOrWhiteSpace($env:HEDDLE_TUI_INSTALL_VERSION)) {
    $Version = $env:HEDDLE_TUI_INSTALL_VERSION.Trim()
}
if ([string]::IsNullOrWhiteSpace($Dir) -and
    -not [string]::IsNullOrWhiteSpace($env:HEDDLE_TUI_INSTALL_DIR)) {
    $Dir = $env:HEDDLE_TUI_INSTALL_DIR.Trim()
}
if ([string]::IsNullOrWhiteSpace($FromDir) -and
    -not [string]::IsNullOrWhiteSpace($env:HEDDLE_TUI_INSTALL_FROM_DIR)) {
    $FromDir = $env:HEDDLE_TUI_INSTALL_FROM_DIR.Trim()
}
$uninstall = $Uninstall.IsPresent -or
    ($env:HEDDLE_TUI_INSTALL_UNINSTALL -match '^(?i:1|true|yes|on)$')

function Resolve-LatestTag {
    $request = [System.Net.HttpWebRequest]::Create("$releases/latest")
    $request.AllowAutoRedirect = $false
    $request.UserAgent = 'heddle-tui-installer'
    $request.Timeout = 30000
    try {
        $response = $request.GetResponse()
    }
    catch [System.Net.WebException] {
        if ($null -eq $_.Exception.Response) { throw }
        $response = $_.Exception.Response
    }
    try {
        $location = $response.Headers['Location']
    }
    finally {
        $response.Close()
    }
    if ([string]::IsNullOrWhiteSpace($location)) {
        throw "Das neueste Release lie${ss} sich nicht ermitteln."
    }
    $tag = ($location.TrimEnd('/') -split '/')[-1]
    if ($tag -notmatch '^v[0-9]') {
        throw "Das neueste Release lie${ss} sich nicht ermitteln (Antwort: $location)."
    }
    return $tag
}

function Save-Url {
    param([string]$Url, [string]$Path)
    $last = $null
    for ($attempt = 1; $attempt -le 3; $attempt++) {
        try {
            Invoke-WebRequest -UseBasicParsing -UserAgent 'heddle-tui-installer' `
                -Uri $Url -OutFile $Path
            return
        }
        catch {
            $last = $_
            Start-Sleep -Seconds $attempt
        }
    }
    throw "Download fehlgeschlagen: $Url ($($last.Exception.Message))"
}

function Get-ExpectedHash {
    param([string]$ChecksumsPath, [string]$Asset)
    foreach ($line in [System.IO.File]::ReadAllLines($ChecksumsPath)) {
        if ($line.Trim() -match '^([0-9a-fA-F]{64})\s+\*?(.+)$') {
            if ($Matches[2].Trim() -eq $Asset) {
                return $Matches[1].ToLowerInvariant()
            }
        }
    }
    throw "checksums.txt enth${ae}lt keinen Eintrag f${ue}r $Asset"
}

function Test-ArchiveLayout {
    param([string]$ZipPath)
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $archive = [System.IO.Compression.ZipFile]::OpenRead($ZipPath)
    try {
        $seen = @()
        foreach ($entry in $archive.Entries) {
            $name = $entry.FullName -replace '\\', '/'
            if ($name.EndsWith('/')) {
                throw "Archiv enth${ae}lt ein Verzeichnis: $name"
            }
            if ($name -ne $assetFile) {
                throw "Archiv enth${ae}lt eine unerwartete Datei: $name"
            }
            $seen += $name
        }
        if ($seen -notcontains $assetFile) {
            throw "Archiv enth${ae}lt keine Datei $assetFile"
        }
    }
    finally {
        $archive.Dispose()
    }
}

function Install-BinaryFile {
    param([string]$Source, [string]$Target)
    $parent = Split-Path -Parent $Target
    $name = [System.IO.Path]::GetFileName($Target)
    $staged = Join-Path $parent ('.' + $name + '.' + [System.Guid]::NewGuid().ToString('N') + '.tmp')
    Copy-Item -LiteralPath $Source -Destination $staged -Force

    $backup = $Target + '.old'
    if (Test-Path -LiteralPath $backup) {
        Remove-Item -LiteralPath $backup -Force -ErrorAction SilentlyContinue
    }
    if (Test-Path -LiteralPath $Target) {
        Move-Item -LiteralPath $Target -Destination $backup -Force
    }
    try {
        Move-Item -LiteralPath $staged -Destination $Target -Force
    }
    catch {
        if (Test-Path -LiteralPath $backup) {
            Move-Item -LiteralPath $backup -Destination $Target -Force -ErrorAction SilentlyContinue
        }
        Remove-Item -LiteralPath $staged -Force -ErrorAction SilentlyContinue
        throw
    }
    if (Test-Path -LiteralPath $backup) {
        Remove-Item -LiteralPath $backup -Force -ErrorAction SilentlyContinue
    }
}

function Get-UserPath {
    $key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment')
    if ($null -eq $key) { return '' }
    try {
        $value = $key.GetValue('Path', '', [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)
        if ($null -eq $value) { return '' }
        return [string]$value
    }
    finally {
        $key.Close()
    }
}

function Write-UserPath {
    param([string]$Value)
    $key = [Microsoft.Win32.Registry]::CurrentUser.CreateSubKey('Environment')
    if ($null -eq $key) {
        throw "PATH lie${ss} sich nicht schreiben (HKCU\Environment)."
    }
    try {
        if ([string]::IsNullOrEmpty($Value)) {
            $key.DeleteValue('Path', $false)
            return
        }
        $key.SetValue('Path', $Value, [Microsoft.Win32.RegistryValueKind]::ExpandString)
    }
    finally {
        $key.Close()
    }
}

function Test-PathEntry {
    param([string]$PathValue, [string]$DirFull)
    $normalized = $DirFull.TrimEnd('\')
    foreach ($part in ($PathValue -split ';')) {
        if ($part.Trim().TrimEnd('\').Equals($normalized, [System.StringComparison]::OrdinalIgnoreCase)) {
            return $true
        }
    }
    return $false
}

function Add-UserPathEntry {
    param([string]$DirFull)
    $value = Get-UserPath
    if (Test-PathEntry -PathValue $value -DirFull $DirFull) {
        return $false
    }
    if ([string]::IsNullOrWhiteSpace($value)) {
        $newValue = $DirFull
    }
    else {
        $newValue = $value.TrimEnd(';') + ';' + $DirFull
    }
    Write-UserPath -Value $newValue
    return $true
}

function Clear-UserPathEntry {
    param([string]$DirFull)
    $value = Get-UserPath
    if ([string]::IsNullOrWhiteSpace($value)) {
        return $false
    }
    $normalized = $DirFull.TrimEnd('\')
    $kept = @()
    $removed = $false
    foreach ($part in ($value -split ';')) {
        if ([string]::IsNullOrWhiteSpace($part)) { continue }
        if ($part.Trim().TrimEnd('\').Equals($normalized, [System.StringComparison]::OrdinalIgnoreCase)) {
            $removed = $true
            continue
        }
        $kept += $part.Trim()
    }
    if (-not $removed) {
        return $false
    }
    Write-UserPath -Value ($kept -join ';')
    return $true
}

if ([string]::IsNullOrWhiteSpace($Dir)) {
    if ([string]::IsNullOrWhiteSpace($env:LOCALAPPDATA)) {
        throw 'LOCALAPPDATA ist nicht gesetzt; bitte -Dir angeben.'
    }
    $Dir = Join-Path $env:LOCALAPPDATA 'Programs\heddle-tui'
}
$dirFull = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Dir)
$exe = Join-Path $dirFull $assetFile

if ($uninstall) {
    foreach ($candidate in @($exe, ($exe + '.old'))) {
        Remove-Item -LiteralPath $candidate -Force -ErrorAction SilentlyContinue
    }
    if (Test-Path -LiteralPath $dirFull) {
        $rest = @(Get-ChildItem -LiteralPath $dirFull -Force)
        if ($rest.Count -eq 0) {
            try {
                Remove-Item -LiteralPath $dirFull -Force
            }
            catch {
                Write-Output "Hinweis: $dirFull lie${ss} sich nicht l${oe}schen und bleibt."
            }
        }
        else {
            Write-Output "Hinweis: $dirFull enth${ae}lt weitere Dateien und bleibt."
        }
    }
    if (Clear-UserPathEntry -DirFull $dirFull) {
        Write-Output "PATH-Eintrag entfernt: $dirFull (neues Terminal n${oe}tig)."
    }
    Write-Output "heddle-tui entfernt: $exe"
    Write-Output 'Die heddle-Daten bleiben erhalten.'
    $global:LASTEXITCODE = 0
    return
}

$machine = $env:PROCESSOR_ARCHITECTURE
if ($env:PROCESSOR_ARCHITEW6432) {
    $machine = $env:PROCESSOR_ARCHITEW6432
}
if ([string]::IsNullOrWhiteSpace($machine)) {
    throw "Die Prozessorarchitektur lie${ss} sich nicht ermitteln."
}
switch ($machine.ToUpperInvariant()) {
    'AMD64' { $arch = 'amd64' }
    'ARM64' { $arch = 'arm64' }
    default { throw "nicht unterst${ue}tzte Architektur: $machine (nur AMD64 und ARM64)" }
}

$fromFull = ''
if (-not [string]::IsNullOrWhiteSpace($FromDir)) {
    $fromFull = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($FromDir)
    if (-not (Test-Path -LiteralPath $fromFull -PathType Container)) {
        throw "Ordner fehlt: $fromFull"
    }
}

if ([string]::IsNullOrWhiteSpace($Version)) {
    if ($fromFull) {
        $pattern = "heddle-tui_*_windows_$arch.zip"
        $found = @(Get-ChildItem -LiteralPath $fromFull -Filter $pattern -File)
        if ($found.Count -eq 0) {
            throw "kein Archiv f${ue}r windows/$arch in $fromFull"
        }
        if ($found.Count -gt 1) {
            throw "mehrere Archive in $fromFull; bitte -Version angeben"
        }
        if ($found[0].Name -notmatch ('^heddle-tui_(.+)_windows_' + [regex]::Escape($arch) + '\.zip$')) {
            throw "Version lie${ss} sich nicht aus $($found[0].Name) lesen"
        }
        $Version = $Matches[1]
    }
    else {
        $Version = Resolve-LatestTag
    }
}

if ($Version -notmatch '^v[0-9]') {
    throw "-Version erwartet einen Tag wie v0.1.0, nicht `"$Version`"."
}

$asset = "heddle-tui_${Version}_windows_${arch}.zip"
$tmp = Join-Path ([System.IO.Path]::GetTempPath()) ('heddle-tui-install.' + [System.Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $tmp -Force | Out-Null
try {
    $download = Join-Path $tmp 'download'
    New-Item -ItemType Directory -Path $download -Force | Out-Null
    if ($fromFull) {
        $sourceAsset = Join-Path $fromFull $asset
        $sourceSums = Join-Path $fromFull 'checksums.txt'
        if (-not (Test-Path -LiteralPath $sourceAsset)) { throw "Archiv fehlt: $sourceAsset" }
        if (-not (Test-Path -LiteralPath $sourceSums)) { throw "Pr${ue}fsummen fehlen: $sourceSums" }
        Copy-Item -LiteralPath $sourceAsset -Destination $download -Force
        Copy-Item -LiteralPath $sourceSums -Destination $download -Force
    }
    else {
        Save-Url -Url "$releases/download/$Version/$asset" -Path (Join-Path $download $asset)
        Save-Url -Url "$releases/download/$Version/checksums.txt" -Path (Join-Path $download 'checksums.txt')
    }

    $zip = Join-Path $download $asset
    $expected = Get-ExpectedHash -ChecksumsPath (Join-Path $download 'checksums.txt') -Asset $asset
    $actual = (Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash.ToLowerInvariant()
    if ($actual -ne $expected) {
        throw "SHA-256 stimmt nicht: $asset"
    }
    Test-ArchiveLayout -ZipPath $zip

    $extract = Join-Path $tmp 'extract'
    Expand-Archive -LiteralPath $zip -DestinationPath $extract -Force
    $binary = Join-Path $extract $assetFile
    if (-not (Test-Path -LiteralPath $binary -PathType Leaf)) {
        throw "Archiv enth${ae}lt keine Datei $assetFile"
    }
    New-Item -ItemType Directory -Path $dirFull -Force | Out-Null
    Install-BinaryFile -Source $binary -Target $exe

    $installed = & $exe --version
    if ($LASTEXITCODE -ne 0) {
        throw "$exe --version schlug fehl"
    }
    Write-Output "Installiert: $exe"
    Write-Output $installed
    if (-not ($installed -match [regex]::Escape($Version))) {
        Write-Output "Hinweis: Die gemeldete Version enth${ae}lt nicht `"$Version`"; bitte `"$exe --version`" pr${ue}fen."
    }
    if (Add-UserPathEntry -DirFull $dirFull) {
        Write-Output "PATH erg${ae}nzt: $dirFull (neues Terminal n${oe}tig)."
    }
}
finally {
    Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
}
