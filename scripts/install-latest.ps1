[CmdletBinding()]
param(
    [string]$InstallRoot = (Join-Path $HOME '.gogo'),
    [ValidatePattern('^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$')]
    [string]$Repository = 'shoker537/GoGo'
)

$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.IO.Compression.FileSystem

$release = Invoke-RestMethod -Uri "https://api.github.com/repos/$Repository/releases/latest" -Headers @{
    Accept = 'application/vnd.github+json'
    'User-Agent' = 'GoGo-Windows-Installer'
}
$assetPattern = '^gogo-sdk-go([0-9]+\.[0-9]+\.[0-9]+)-windows-amd64\.zip$'
$assets = @($release.assets | Where-Object { $_.name -match $assetPattern })
if ($assets.Count -ne 1) { throw "Release $($release.tag_name) must contain exactly one Windows SDK ZIP." }
$asset = $assets[0]
$version = [regex]::Match($asset.name, $assetPattern).Groups[1].Value
if ($asset.digest -notmatch '^sha256:([a-fA-F0-9]{64})$') {
    throw "GitHub did not provide a SHA-256 digest for $($asset.name)."
}
$digest = $Matches[1]

$root = [IO.Directory]::CreateDirectory(
    $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($InstallRoot)
).FullName
$destination = Join-Path $root "go$version"
$lock = [IO.File]::Open((Join-Path $root '.install.lock'), 'OpenOrCreate', 'ReadWrite', 'None')
$stage = Join-Path $root ('.gogo-install-' + [guid]::NewGuid().ToString())
$backup = Join-Path $stage 'previous'
$preserveStage = $false

try {
    if (Test-Path -LiteralPath $destination) {
        $existing = Get-Item -LiteralPath $destination -Force
        $versionFile = Join-Path $destination 'VERSION'
        if (!$existing.PSIsContainer -or ($existing.Attributes -band [IO.FileAttributes]::ReparsePoint) -or
            !(Test-Path -LiteralPath (Join-Path $destination 'bin/go-original.exe') -PathType Leaf) -or
            !(Test-Path -LiteralPath $versionFile -PathType Leaf) -or
            (Get-Content -LiteralPath $versionFile -TotalCount 1) -ne "go$version") {
            throw "Cannot replace a directory that is not a GoGo SDK for Go ${version}: $destination"
        }
    }

    $null = [IO.Directory]::CreateDirectory($stage)
    $zip = Join-Path $stage $asset.name
    Invoke-WebRequest -UseBasicParsing -Uri $asset.browser_download_url -OutFile $zip
    if ((Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash -ne $digest) {
        throw "SHA-256 verification failed for $($asset.name)."
    }

    $sdk = Join-Path $stage 'sdk'
    [IO.Compression.ZipFile]::ExtractToDirectory($zip, $sdk)
    foreach ($file in 'bin/go.exe', 'bin/go-original.exe', 'bin/gofmt.exe', 'VERSION', 'src/runtime/runtime.go') {
        if (!(Test-Path -LiteralPath (Join-Path $sdk $file) -PathType Leaf)) {
            throw "Missing $file in the downloaded SDK."
        }
    }
    if ((Get-Content -LiteralPath (Join-Path $sdk 'VERSION') -TotalCount 1) -ne "go$version") {
        throw "The SDK version does not match the archive name."
    }

    if (Test-Path -LiteralPath $destination) {
        [IO.Directory]::Move($destination, $backup)
    }
    try {
        [IO.Directory]::Move($sdk, $destination)
    } catch {
        if ([IO.Directory]::Exists($backup)) {
            $preserveStage = $true
            try {
                [IO.Directory]::Move($backup, $destination)
                $preserveStage = $false
            } catch {
                throw "Update failed and the previous SDK could not be restored. It is at $backup. $_"
            }
        }
        throw
    }
    Write-Output "Installed GoGo $($release.tag_name) (Go $version) at $destination"
} finally {
    try {
        if (!$preserveStage -and [IO.Directory]::Exists($stage) -and
            [IO.Path]::GetDirectoryName([IO.Path]::GetFullPath($stage)) -eq $root.TrimEnd('\', '/')) {
            [IO.Directory]::Delete($stage, $true)
        }
    } finally {
        $lock.Dispose()
    }
}
