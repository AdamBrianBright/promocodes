# Rehearse on an ephemeral runner. Never grant a test certificate trust on a developer PC.
$ErrorActionPreference = 'Stop'
if (!$IsWindows -or $env:GITHUB_ACTIONS -ne 'true' -or $env:RUNNER_ENVIRONMENT -ne 'github-hosted') {
    throw 'Signing rehearsals require a GitHub-hosted Windows runner.'
}
. (Join-Path $PSScriptRoot 'windows-signing.ps1')
$tool = Get-SignTool
$release = Join-Path $PSScriptRoot 'windows-release.ps1'

function Assert-Rejected {
    param([string] $Reason, [scriptblock] $Check)
    try { & $Check } catch {
        if ($_.Exception.Message -notlike "*$Reason*") { throw }
        Write-Host "Rejected as expected: $($_.Exception.Message)"
        return
    }
    throw "Verification accepted invalid input. Expected $Reason."
}

$cert = New-SelfSignedCertificate -Type CodeSigningCert -Subject "CN=Promocodes CI test $env:GITHUB_RUN_ID" `
    -CertStoreLocation Cert:\CurrentUser\My -KeyExportPolicy NonExportable -NotAfter (Get-Date).AddHours(1)
$thumbprint = $cert.Thumbprint
try {
    $public = Join-Path $env:RUNNER_TEMP 'test-signer.cer'
    Export-Certificate -Cert $cert -FilePath $public | Out-Null
    Import-Certificate -FilePath $public -CertStoreLocation Cert:\LocalMachine\Root | Out-Null
    $env:PROMOCODES_TEST_THUMBPRINT = $thumbprint
    # Even with a test certificate available, a real signing job must require Azure.
    Remove-Item Env:\AZURE_SIGNING_ENDPOINT -ErrorAction SilentlyContinue
    Assert-Rejected 'Missing or invalid Microsoft Artifact Signing configuration' {
        & $release -Mode Sign -Tag v0.0.0-snapshot
    }
    task release:snapshot
    if ($LASTEXITCODE -ne 0) { throw 'Signed snapshot failed.' }
    Remove-Item Env:\PROMOCODES_TEST_THUMBPRINT

    # Exercise the actual install and publication gates without Azure or a release token.
    & $release -Mode Smoke -Tag v0.0.0-snapshot
    & $release -Mode Verify -Tag v0.0.0-snapshot
    Assert-Rejected 'does not match' { & $release -Mode Verify -Tag v0.0.1 }
    Assert-Rejected 'Invalid Authenticode' { Assert-WindowsSignature $tool 'dist/Promocodes.exe' }
    $binary = 'dist/packages/Promocodes.exe'
    Assert-Rejected 'Unexpected publisher' { Assert-WindowsSignature $tool $binary 'CN=Wrong publisher' }

    $unstamped = Join-Path $env:RUNNER_TEMP 'unstamped.exe'
    Copy-Item -LiteralPath 'dist/Promocodes.exe' -Destination $unstamped
    & $tool sign /fd SHA256 /sha1 $thumbprint $unstamped
    if ($LASTEXITCODE -ne 0) { throw 'Could not create the untimestamped fixture.' }
    Assert-Rejected 'Missing timestamp' { Assert-WindowsSignature $tool $unstamped }

    # Change one byte of application code while preserving the signature block.
    $bytes = [IO.File]::ReadAllBytes((Resolve-Path $binary).Path)
    $bytes[4096] = $bytes[4096] -bxor 1
    [IO.File]::WriteAllBytes((Resolve-Path $binary).Path, $bytes)
    Assert-Rejected 'Invalid Authenticode' { & $release -Mode Verify -Tag v0.0.0-snapshot }
} finally {
    Remove-Item Env:\PROMOCODES_TEST_THUMBPRINT -ErrorAction SilentlyContinue
    Remove-Item "Cert:\LocalMachine\Root\$thumbprint" -ErrorAction SilentlyContinue
    Remove-Item "Cert:\CurrentUser\My\$thumbprint" -DeleteKey
}
