param(
    [Parameter(Mandatory = $true)][string]$Model,
    [Parameter(Mandatory = $true)][string]$Output
)

$ErrorActionPreference = 'Stop'
$reader = [IO.BinaryReader]::new([IO.File]::OpenRead((Resolve-Path -LiteralPath $Model).Path))
$utf8 = [Text.UTF8Encoding]::new($false, $true)
try {
    $headerSize = $reader.ReadUInt32()
    if ($headerSize -eq 0 -or $headerSize -gt 1MB) { throw 'Invalid Kroko model header' }
    $header = $utf8.GetString($reader.ReadBytes($headerSize)) | ConvertFrom-Json
    if ([string]$header.free -ne 'true') { throw 'Expected a Kroko Community model' }

    foreach ($block in 'encoder', 'decoder', 'joiner') {
        $size = $reader.ReadUInt32()
        if ($size -gt ($reader.BaseStream.Length - $reader.BaseStream.Position)) {
            throw "Truncated $block block"
        }
        $null = $reader.BaseStream.Seek($size, [IO.SeekOrigin]::Current)
    }

    $size = $reader.ReadUInt32()
    if ($size -eq 0 -or $size -gt 16MB -or $size -gt ($reader.BaseStream.Length - $reader.BaseStream.Position)) {
        throw 'Invalid token block'
    }
    $tokens = $utf8.GetString($reader.ReadBytes($size))
} finally {
    $reader.Dispose()
}

# These scores are synthetic. A constant negative score favors fewer pieces.
$lines = foreach ($line in ($tokens -split '\r?\n')) {
    if ($line.Trim().Length -eq 0) { continue }
    if ($line -notmatch '^(?<piece>\S+)[ \t]+[0-9]+[ \t]*$') {
        throw "Unexpected token table row: $line"
    }
    $Matches.piece + [char]9 + '-1'
}
if ($lines.Count -eq 0) { throw 'No tokens found' }
[IO.File]::WriteAllLines($ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Output), [string[]]$lines, $utf8)
Write-Host "Wrote $($lines.Count) tokens to $Output"
