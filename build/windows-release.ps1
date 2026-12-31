param(
    [Parameter(Mandatory)]
    [string] $Tag
)

$ErrorActionPreference = 'Stop'
if (!$IsWindows) { throw 'Windows packaging requires Windows and Inno Setup 6.' }
if ($Tag -cnotmatch '^v(\d+\.\d+\.\d+)(?:-[0-9A-Za-z.-]+)?$') { throw 'Invalid release tag.' }
$numericVersion = $Matches[1]
$version = $Tag.Substring(1)
$env:PROMOCODES_TAG = $Tag

$compiler = Join-Path ${env:ProgramFiles(x86)} 'Inno Setup 6\ISCC.exe'
if (!(Test-Path -LiteralPath $compiler)) {
    $compiler = (Get-Command ISCC.exe -CommandType Application).Source
}
$installer = Join-Path $PSScriptRoot 'windows.iss'
$out = (New-Item -ItemType Directory -Force -Path 'dist/packages').FullName

function Test-Installer {
    param([string] $Setup, [string] $Payload)
    $destination = Join-Path $env:RUNNER_TEMP ("Promocodes test " + [guid]::NewGuid())
    $silent = '/VERYSILENT /SUPPRESSMSGBOXES /NORESTART'
    $install = Start-Process -FilePath $Setup -ArgumentList "$silent /DIR=`"$destination`"" -Wait -PassThru
    if ($install.ExitCode -ne 0) { throw "Setup failed with exit code $($install.ExitCode)" }
    $installed = Join-Path $destination (Split-Path $Payload -Leaf)
    try {
        if ((Get-FileHash $Payload).Hash -ne (Get-FileHash $installed).Hash) {
            throw 'The installed program differs from the portable update.'
        }
    } finally {
        $uninstaller = Join-Path $destination 'unins000.exe'
        $remove = Start-Process -FilePath $uninstaller -ArgumentList $silent -Wait -PassThru
        if ($remove.ExitCode -ne 0 -or (Test-Path -LiteralPath $installed)) {
            throw "Uninstall failed with exit code $($remove.ExitCode)"
        }
    }
    $result = "Verified installation, payload hash and uninstall of $(Split-Path $Setup -Leaf)"
    Write-Host $result
    Add-Content -LiteralPath $env:GITHUB_STEP_SUMMARY -Value $result
}

$targets = @(
    @{ Arch = 'x64'; Platform = 'x64os'; Build = 'windows'; Exe = 'Promocodes.exe' }
    @{ Arch = 'arm64'; Platform = 'arm64'; Build = 'windows-arm64'; Exe = 'Promocodes-arm64.exe' }
)
foreach ($target in $targets) {
    # Run the tagged application's own resource-aware packager. Each target
    # validates the semantic version, PE architecture, GUI flag and resources.
    go run ./build $target.Build
    if ($LASTEXITCODE -ne 0) { throw "Failed to build $($target.Exe)" }
    $exe = Join-Path $out $target.Exe
    Copy-Item -LiteralPath (Join-Path 'dist' $target.Exe) -Destination $exe -Force

    $setupName = "Promocodes-Setup-$($target.Arch)"
    & $compiler /Q "/DReleaseVersion=$version" "/DNumericVersion=$numericVersion" `
        "/DPlatform=$($target.Platform)" "/DExeName=$($target.Exe)" "/DPayloadDir=$out" `
        "/O$out" "/F$setupName" $installer
    if ($LASTEXITCODE -ne 0) { throw "Inno Setup failed for $setupName" }
    $setup = Join-Path $out "$setupName.exe"
    if ((Get-Item $setup).Length -le 0) { throw "Empty package $setup" }
    Write-Host "Built $setupName.exe for $version"
    if ($env:GITHUB_ACTIONS -eq 'true' -and $env:RUNNER_ENVIRONMENT -eq 'github-hosted' -and $env:RUNNER_ARCH -eq $target.Arch) {
        Test-Installer -Setup $setup -Payload $exe
    }
}
