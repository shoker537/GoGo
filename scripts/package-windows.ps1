[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$GoVersion,
    [Parameter(Mandatory)][string]$Output
)

$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.IO.Compression.FileSystem

$sdkRoot = & go env GOROOT
if ($LASTEXITCODE -ne 0) { throw 'Could not locate the official Go SDK.' }
$original = Join-Path $sdkRoot 'bin/go.exe'
$version = & $original version
if ($LASTEXITCODE -ne 0 -or $version -ne "go version go$GoVersion windows/amd64") {
    throw "Expected Go $GoVersion for windows/amd64, found: $version"
}
if (Test-Path -LiteralPath (Join-Path $sdkRoot 'bin/go-original.exe')) {
    throw 'Packaging requires an official Go SDK.'
}

$outputPath = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Output)
if (Test-Path -LiteralPath $outputPath) { throw "Choose a new output directory: $outputPath" }
$null = [IO.Directory]::CreateDirectory($outputPath)
$stage = Join-Path $outputPath ([guid]::NewGuid().ToString())
$standalone = Join-Path $stage 'standalone'
$sdkCopy = Join-Path $stage 'go'
$null = [IO.Directory]::CreateDirectory($standalone)
$proxy = Join-Path $standalone 'go.exe'

try {
    Push-Location (Split-Path -Parent $PSScriptRoot)
    try {
        & $original build -mod=readonly -trimpath -o $proxy .
        if ($LASTEXITCODE -ne 0) { throw "GoGo build failed ($LASTEXITCODE)." }
    } finally {
        Pop-Location
    }

    Copy-Item -LiteralPath $sdkRoot -Destination $sdkCopy -Recurse -Force
    $sdkGo = Join-Path $sdkCopy 'bin/go.exe'
    Rename-Item -LiteralPath $sdkGo -NewName 'go-original.exe'
    Copy-Item -LiteralPath $proxy -Destination $sdkGo
    [IO.Compression.ZipFile]::CreateFromDirectory($sdkCopy, (Join-Path $outputPath "gogo-sdk-go$GoVersion-windows-amd64.zip"))
    [IO.Compression.ZipFile]::CreateFromDirectory($standalone, (Join-Path $outputPath "gogo-proxy-go$GoVersion-windows-amd64.zip"))
} finally {
    if ([IO.Path]::GetDirectoryName([IO.Path]::GetFullPath($stage)) -eq [IO.Path]::GetFullPath($outputPath).TrimEnd('\', '/')) {
        [IO.Directory]::Delete($stage, $true)
    }
}
