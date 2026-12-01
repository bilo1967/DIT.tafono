param(
    [ValidateRange(0, 4294967295)]
    [long]$BuildNumber = 0
)

$ErrorActionPreference = 'Stop'
Push-Location (Join-Path $PSScriptRoot '..')
$temporarySpec = "winres/.build-winres.$PID.json"
try {
    $version = "0.0.$($BuildNumber -shr 16).$($BuildNumber -band 65535)"
    $resources = Get-Content winres/winres.json -Raw | ConvertFrom-Json -AsHashtable
    $info = $resources.RT_VERSION['#1']['0000']
    $info.fixed.file_version = $version
    $info.fixed.product_version = $version
    $info.info['0409'].FileVersion = $version
    $info.info['0409'].ProductVersion = $version
    $info.info['0409'].Build = "$BuildNumber"
    $resources | ConvertTo-Json -Depth 20 | Set-Content -Encoding utf8NoBOM $temporarySpec

    go install github.com/tc-hib/go-winres@v0.3.3
    if ($LASTEXITCODE -ne 0) { throw 'Could not install go-winres' }
    $tool = Join-Path (go env GOPATH) 'bin/go-winres.exe'
    & $tool make --arch amd64 --in $temporarySpec --out cmd/dit-tafono/rsrc
    if ($LASTEXITCODE -ne 0) { throw 'Could not generate Windows resources' }

    $stamp = "github.com/bilo1967/DIT.tafono/internal/desktop.buildNumber=$BuildNumber"
    go build -mod=mod -tags production -trimpath "-ldflags=-s -w -H=windowsgui -X $stamp" -o dist/DIT.tafono.exe ./cmd/dit-tafono
    if ($LASTEXITCODE -ne 0) { throw 'Could not build DIT.tafono Portable' }

    $built = (Get-Item dist/DIT.tafono.exe).VersionInfo
    if ($built.FileVersion -ne $version -or $built.ProductVersion -ne $version -or
        $built.ProductName -ne 'DIT.tafono Portable' -or
        $built.CompanyName -ne 'DIT - University of Bologna' -or
        $built.Comments -ne 'Author: Gabriele Carioli' -or $built.Language -notlike 'English*') {
        throw 'Unexpected Windows version information'
    }
}
finally {
    Remove-Item $temporarySpec -ErrorAction SilentlyContinue
    Pop-Location
}
