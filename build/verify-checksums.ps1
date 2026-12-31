$ErrorActionPreference = 'Stop'
$expected = @('Promocodes.exe', 'Promocodes-arm64.exe', 'Promocodes-Setup-x64.exe', 'Promocodes-Setup-arm64.exe')
foreach ($line in Get-Content -LiteralPath 'dist/goreleaser/checksums.txt') {
    if ($line -notmatch '^([a-f0-9]{64}) [ *](.+)$') { throw 'Malformed checksum entry.' }
    $hash, $name = $Matches[1], $Matches[2]
    if ($name -cnotin $expected) { throw "Unexpected or duplicate file $name" }
    $path = Join-Path 'dist/packages' $name
    if ((Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash -ne $hash) { throw "Checksum mismatch for $name" }
    $expected = @($expected | Where-Object { $_ -cne $name })
    Write-Host "$name verified"
}
if ($expected.Count) { throw "Missing checksums for $expected" }
