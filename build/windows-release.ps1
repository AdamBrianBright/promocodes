param(
    [Parameter(Mandatory)]
    [ValidateSet('Snapshot', 'Sign', 'Verify', 'Smoke')]
    [string] $Mode,
    [Parameter(Mandatory)]
    [string] $Tag
)

$ErrorActionPreference = 'Stop'
if (!$IsWindows) { throw 'Windows packaging requires Windows.' }
. (Join-Path $PSScriptRoot 'windows-signing.ps1')
if ($Tag -cnotmatch '^v(\d+\.\d+\.\d+)(?:-[0-9A-Za-z.-]+)?$') { throw 'Invalid release tag.' }
$numericVersion = $Matches[1]
$version = $Tag.Substring(1)
$hosted = $env:GITHUB_ACTIONS -eq 'true' -and $env:RUNNER_ENVIRONMENT -eq 'github-hosted'

function Test-Installer {
    param([string] $Setup, [string] $Payload, [string] $Publisher)
    $destination = Join-Path $env:RUNNER_TEMP ("Promocodes test " + [guid]::NewGuid())
    $silent = '/VERYSILENT /SUPPRESSMSGBOXES /NORESTART'
    $install = Start-Process -FilePath $Setup -ArgumentList "$silent /DIR=`"$destination`"" -Wait -PassThru
    if ($install.ExitCode -ne 0) { throw "Setup failed with exit code $($install.ExitCode)" }
    $installed = Join-Path $destination (Split-Path $Payload -Leaf)
    $uninstaller = Join-Path $destination 'unins000.exe'
    if ($Publisher) {
        $null = Assert-WindowsSignature -Tool $tool -Path $uninstaller -Publisher $Publisher
    }
    try {
        if ((Get-FileHash $Payload).Hash -ne (Get-FileHash $installed).Hash) {
            throw 'The installed program differs from the portable update.'
        }
    } finally {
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
if ($Mode -eq 'Smoke' -and (!$hosted -or $env:RUNNER_ARCH -notin $targets.Arch)) {
    throw 'The installation test requires a supported GitHub-hosted Windows runner.'
}

$out = (New-Item -ItemType Directory -Force -Path 'dist/packages').FullName
$snapshot = $Mode -eq 'Snapshot'
$buildInstallers = $snapshot -or $Mode -eq 'Sign'
$signed = !$snapshot -or $env:PROMOCODES_TEST_THUMBPRINT
$publisher = $null
if ($signed) { $tool = Get-SignTool }
if ($snapshot) {
    if ($Tag -cne 'v0.0.0-snapshot') { throw 'Snapshots require v0.0.0-snapshot.' }
    $env:PROMOCODES_TAG = $Tag
}
if ($buildInstallers) {
    $compiler = Join-Path ${env:ProgramFiles(x86)} 'Inno Setup 6\ISCC.exe'
    if (!(Test-Path -LiteralPath $compiler)) {
        $compiler = (Get-Command ISCC.exe -CommandType Application).Source
    }
    $installer = Join-Path $PSScriptRoot 'windows.iss'
    $innoOptions = @()
    if ($signed) {
        $signOptions = @('sign', '/fd', 'SHA256', '/tr', 'http://timestamp.acs.microsoft.com', '/td', 'SHA256')
        if ($snapshot) {
            if (!$hosted -or $env:PROMOCODES_TEST_THUMBPRINT -notmatch '^[A-F0-9]{40}$') {
                throw 'Test certificates are restricted to snapshots on disposable GitHub runners.'
            }
            $signOptions += '/sha1', $env:PROMOCODES_TEST_THUMBPRINT
        } else {
            $signOptions += Get-ArtifactSigningArguments
        }
        $innoOptions = '/DSignRelease', (Get-InnoSignTool -Tool $tool -Arguments $signOptions)
    }
}

foreach ($target in $targets) {
    $exe = Join-Path $out $target.Exe
    if ($snapshot) {
        go run ./build $target.Build
        if ($LASTEXITCODE -ne 0) { throw "Failed to build $($target.Exe)" }
        Copy-Item -LiteralPath (Join-Path 'dist' $target.Exe) -Destination $exe -Force
    }
    $info = (Get-Item -LiteralPath $exe).VersionInfo
    if ($info.FileVersion -cne $version -or $info.OriginalFilename -cne $target.Exe) {
        throw "$exe does not match $Tag or its expected filename."
    }
    if ($signed -and $buildInstallers) {
        if ((Get-AuthenticodeSignature -LiteralPath $exe).Status -ne 'NotSigned') {
            throw "Expected an unsigned build of $exe."
        }
        & $tool @signOptions $exe
        if ($LASTEXITCODE -ne 0) { throw "Failed to sign $exe." }
    }
    if ($signed) {
        $publisher = Assert-WindowsSignature -Tool $tool -Path $exe -Publisher $publisher
    }

    $setupName = "Promocodes-Setup-$($target.Arch)"
    $setup = Join-Path $out "$setupName.exe"
    if ($buildInstallers) {
        & $compiler /Q @innoOptions "/DReleaseVersion=$version" "/DNumericVersion=$numericVersion" `
            "/DPlatform=$($target.Platform)" "/DExeName=$($target.Exe)" "/DPayloadDir=$out" `
            "/O$out" "/F$setupName" $installer
        if ($LASTEXITCODE -ne 0) { throw "Inno Setup failed for $setupName" }
    }
    # Inno Setup pads the version resource with spaces.
    $setupVersion = (Get-Item -LiteralPath $setup).VersionInfo.FileVersion.TrimEnd(' ')
    if ($setupVersion -cne $version) {
        throw "$setup has version '$setupVersion', expected '$version'."
    }
    if ($signed) {
        $null = Assert-WindowsSignature -Tool $tool -Path $setup -Publisher $publisher
    }
    if ($Mode -eq 'Smoke' -and $env:RUNNER_ARCH -eq $target.Arch) {
        Test-Installer -Setup $setup -Payload $exe -Publisher $publisher
    }
}
