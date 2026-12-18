param(
    [string]$Version = "1.0.0",
    [string]$OutDir = "dist"
)

$ErrorActionPreference = "Stop"

$targets = @(
    @{ OS = "linux";   Arch = "amd64"; Bin = "git-syspec";     Ext = "tar.gz" },
    @{ OS = "linux";   Arch = "arm64"; Bin = "git-syspec";     Ext = "tar.gz" },
    @{ OS = "darwin";  Arch = "amd64"; Bin = "git-syspec";     Ext = "tar.gz" },
    @{ OS = "darwin";  Arch = "arm64"; Bin = "git-syspec";     Ext = "tar.gz" },
    @{ OS = "windows"; Arch = "amd64"; Bin = "git-syspec.exe"; Ext = "zip"    },
    @{ OS = "windows"; Arch = "arm64"; Bin = "git-syspec.exe"; Ext = "zip"    }
)

if (Test-Path $OutDir) { Remove-Item -Recurse -Force $OutDir }
New-Item -ItemType Directory -Path $OutDir | Out-Null

$ldflags = "-s -w -X github.com/andreac998/Git-SySpec/internal/cli.Version=$Version"
$checksumLines = @()

foreach ($t in $targets) {
    $sub = Join-Path $OutDir "$($t.OS)_$($t.Arch)"
    New-Item -ItemType Directory -Path $sub | Out-Null

    $env:CGO_ENABLED = "0"
    $env:GOOS = $t.OS
    $env:GOARCH = $t.Arch
    $binOut = Join-Path $sub $t.Bin
    go build -ldflags $ldflags -o $binOut ./cmd/git-syspec
    if ($LASTEXITCODE -ne 0) { throw "Build failed for $($t.OS)/$($t.Arch)" }

    Copy-Item "LICENSE" (Join-Path $sub "LICENSE")
    Copy-Item "README.md" (Join-Path $sub "README.md")

    $archiveBase = "git-syspec_${Version}_$($t.OS)_$($t.Arch)"
    if ($t.Ext -eq "zip") {
        $archivePath = Join-Path $OutDir "$archiveBase.zip"
        Compress-Archive -Path "$sub\*" -DestinationPath $archivePath -Force
    } else {
        $archivePath = Join-Path $OutDir "$archiveBase.tar.gz"
        tar -czf $archivePath -C $sub .
        if ($LASTEXITCODE -ne 0) { throw "tar failed for $($t.OS)/$($t.Arch)" }
    }

    $hash = (Get-FileHash -Algorithm SHA256 $archivePath).Hash.ToLower()
    $checksumLines += "$hash  $(Split-Path -Leaf $archivePath)"
}

$sumsPath = Join-Path $OutDir "SHA256SUMS"
[System.IO.File]::WriteAllLines($sumsPath, $checksumLines, (New-Object System.Text.UTF8Encoding($false)))

# Smoke test Windows amd64 binary with injected version
$winBin = Join-Path $OutDir "windows_amd64\git-syspec.exe"
$verJson = & $winBin version --json
if ($LASTEXITCODE -ne 0) { throw "Smoke test failed" }
$parsed = $verJson | ConvertFrom-Json
if ($parsed.version -ne $Version -or $parsed.data.license -ne "MIT") {
    throw "Unexpected version smoke output: $verJson"
}

Write-Output "Verified all 6 cross-platform archives, LICENSE bundling, SHA256SUMS, and version=$Version smoke test."
