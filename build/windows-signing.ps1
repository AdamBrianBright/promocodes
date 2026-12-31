# Windows SDK tools are selected by host architecture, even for ARM64 payloads.
function Get-SignTool {
    $kits = Join-Path ([Environment]::GetFolderPath('ProgramFilesX86')) 'Windows Kits\10\bin'
    $tool = Get-ChildItem -Path "$kits\10.*\x64\signtool.exe" -File |
        Sort-Object { [version]$_.Directory.Parent.Name } -Descending | Select-Object -First 1
    if (!$tool) { throw 'Install the Windows SDK with the x64 SignTool.' }
    return $tool.FullName
}

function Get-ArtifactSigningArguments {
    if ($env:AZURE_SIGNING_ENDPOINT -notmatch '^https://[a-z0-9]+\.codesigning\.azure\.net/?$' -or
        !$env:AZURE_SIGNING_ACCOUNT -or !$env:AZURE_SIGNING_PROFILE) {
        throw 'Missing or invalid Microsoft Artifact Signing configuration. See docs/WINDOWS_SIGNING.md.'
    }

    # Use the same pinned client for the application and Inno Setup's SignTool.
    $client = Join-Path $env:RUNNER_TEMP 'ArtifactSigning'
    $package = "$client.zip"
    $uri = 'https://api.nuget.org/v3-flatcontainer/microsoft.artifactsigning.client/1.0.151/microsoft.artifactsigning.client.1.0.151.nupkg'
    Invoke-WebRequest -Uri $uri -OutFile $package -MaximumRetryCount 2
    if ((Get-FileHash -LiteralPath $package -Algorithm SHA256).Hash -ne
        '35375a4bc4e1102da729fc3d8d9925f774c3baae6b8b7ff6398d948ca9ab0d8a') {
        throw 'Microsoft Artifact Signing client checksum mismatch.'
    }
    Expand-Archive -LiteralPath $package -DestinationPath $client
    $metadata = Join-Path $client 'metadata.json'
    @{
        Endpoint = $env:AZURE_SIGNING_ENDPOINT
        CodeSigningAccountName = $env:AZURE_SIGNING_ACCOUNT
        CertificateProfileName = $env:AZURE_SIGNING_PROFILE
        CorrelationId = "$env:GITHUB_RUN_ID-$env:GITHUB_RUN_ATTEMPT"
        # Use only the Azure CLI session established by azure/login with OIDC.
        ExcludeCredentials = @(
            'EnvironmentCredential', 'ManagedIdentityCredential', 'WorkloadIdentityCredential',
            'SharedTokenCacheCredential', 'VisualStudioCredential', 'VisualStudioCodeCredential',
            'AzurePowerShellCredential', 'AzureDeveloperCliCredential', 'InteractiveBrowserCredential'
        )
    } | ConvertTo-Json | Set-Content -LiteralPath $metadata -Encoding utf8NoBOM
    return '/dlib', (Join-Path $client 'bin\x64\Azure.CodeSigning.Dlib.dll'), '/dmdf', $metadata
}

function Get-InnoSignTool {
    param([string] $Tool, [string[]] $Arguments)
    # Inno replaces $q with quotes and $f with the quoted name of each file.
    $parts = @($Tool) + $Arguments | ForEach-Object { '$q' + $_.Replace('$', '$$') + '$q' }
    return '/SPromocodesSigner=' + ($parts -join ' ') + ' $f'
}

function Assert-WindowsSignature {
    param([string] $Tool, [string] $Path, [string] $Publisher)
    $signature = Get-AuthenticodeSignature -LiteralPath $Path
    if ($signature.Status -ne 'Valid' -or !$signature.SignerCertificate) {
        throw "Invalid Authenticode signature on $Path ($($signature.Status))."
    }
    if (!$signature.TimeStamperCertificate) { throw "Missing timestamp on $Path." }
    $subject = $signature.SignerCertificate.Subject
    if (!$subject -or ($Publisher -and $subject -cne $Publisher)) {
        throw "Unexpected publisher on $Path."
    }
    & $Tool verify /pa /all /tw $Path | Out-Host
    if ($LASTEXITCODE -ne 0) { throw "SignTool verification failed for $Path." }
    Write-Host "Verified Authenticode signature and timestamp on $(Split-Path $Path -Leaf) ($subject)"
    return $subject
}
