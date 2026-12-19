[CmdletBinding()]
param(
    [string]$GoRoot,
    [string]$Output = (Join-Path $HOME '.gogo\sdk')
)
$ErrorActionPreference = 'Stop'
$project = Split-Path -Parent $PSScriptRoot

function Invoke-SdkGo([string]$binary, [string[]]$arguments) {
    & $binary @arguments
    if ($LASTEXITCODE -ne 0) { throw "Go exited with $LASTEXITCODE" }
}

$saved = @{}
$stage = $null
try {
    foreach ($key in 'GOROOT','GOOS','GOARCH','GOFLAGS','GOTOOLCHAIN','GOWORK') {
        $saved[$key] = [Environment]::GetEnvironmentVariable($key)
        [Environment]::SetEnvironmentVariable($key, $null)
    }
    $env:GOTOOLCHAIN = 'local'
    $env:GOWORK = 'off'
    if (!$GoRoot) { $GoRoot = Invoke-SdkGo 'go.exe' @('env','GOROOT') }
    $root = (Get-Item -LiteralPath $GoRoot).FullName.TrimEnd('\')
    $go = Join-Path $root 'bin\go.exe'
    foreach ($name in 'bin\go.exe','bin\gofmt.exe','src\runtime\runtime.go') {
        if (!(Test-Path -LiteralPath (Join-Path $root $name) -PathType Leaf)) { throw "Missing $name" }
    }
    if (Test-Path -LiteralPath "$root\bin\go-original.exe") { throw 'Expected an official SDK' }
    Invoke-SdkGo $go @('version')
    if ((Invoke-SdkGo $go @('env','GOROOT')) -ne $root) { throw 'Inconsistent GOROOT' }

    $dest = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Output).TrimEnd('\')
    if ((Test-Path -LiteralPath $dest) -or $dest.StartsWith("$root\", [StringComparison]::OrdinalIgnoreCase)) {
        throw 'Choose a new directory outside the source SDK'
    }
    $parent = Split-Path -Parent $dest
    [void][IO.Directory]::CreateDirectory($parent)
    $stage = (New-Item -ItemType Directory -Path (Join-Path $parent ('.gogo-' + [guid]::NewGuid()))).FullName
    $sdk = Join-Path $stage 'sdk'
    Push-Location -LiteralPath $project
    try { Invoke-SdkGo $go @('build','-mod=readonly','-o',"$stage\proxy.exe",'.') }
    finally { Pop-Location }

    Copy-Item -LiteralPath $root -Destination $sdk -Recurse -Force
    $proxy = Join-Path $sdk 'bin\go.exe'
    Rename-Item -LiteralPath $proxy -NewName 'go-original.exe' -Force
    Move-Item -LiteralPath "$stage\proxy.exe" -Destination $proxy
    Invoke-SdkGo $proxy @('version')
    if ((Invoke-SdkGo $proxy @('env','GOROOT')) -ne $sdk) { throw 'SDK discovery failed' }
    Push-Location -LiteralPath "$project\examples\extension-methods"
    try { $result = Invoke-SdkGo $proxy @('run','.') }
    finally { Pop-Location }
    if (($result -join '|') -ne '[1 2 3 4 5 6]|gogo true|1') { throw "Unexpected output $result" }
    [IO.Directory]::Move($sdk, $dest)
    Write-Output "Installed GoGo at $dest"
} finally {
    foreach ($key in $saved.Keys) { [Environment]::SetEnvironmentVariable($key,$saved[$key]) }
    if ($stage -and (Split-Path -Parent $stage) -eq $parent -and (Split-Path -Leaf $stage) -match '^\.gogo-[0-9a-f-]{36}$') {
        Remove-Item -LiteralPath $stage -Recurse -Force
    }
}
