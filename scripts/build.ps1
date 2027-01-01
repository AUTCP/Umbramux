$ErrorActionPreference = "Stop"

$distRoot = "dist"
New-Item -ItemType Directory -Force -Path $distRoot | Out-Null

$targets = @(
    @{ GOOS = "linux";   GOARCH = "amd64"; Suffix = "linux-amd64";   Ext = "" },
    @{ GOOS = "linux";   GOARCH = "arm64"; Suffix = "linux-arm64";   Ext = "" },
    @{ GOOS = "windows"; GOARCH = "amd64"; Suffix = "windows-amd64"; Ext = ".exe" }
)

foreach ($t in $targets) {
    $s = $t.Suffix
    $ext = $t.Ext
    Write-Host "==> Building Umbramux modular packages for $s ..."

    $tdir = Join-Path $distRoot $s
    $uiDir = Join-Path $tdir "umbramux-ui"
    $uiAssetsDir = Join-Path $uiDir "assets"
    $coreDir = Join-Path $tdir "umbramux-core"
    $featDir = Join-Path $tdir "umbramux-features"

    New-Item -ItemType Directory -Force -Path $tdir, $uiDir, $uiAssetsDir, $coreDir, $featDir | Out-Null

    $env:CGO_ENABLED = "0"
    $env:GOOS = $t.GOOS
    $env:GOARCH = $t.GOARCH
    $modLine = (Get-Content "go.mod" | Where-Object { $_ -match '^module\s+' } | Select-Object -First 1)
    $modPath = ($modLine -replace '^module\s+', '').Trim()
    $ldflags = "-s -w"
    if ($env:UMBRAMUX_REPO -and $modPath) {
        $ldflags = "$ldflags -X $modPath/umbramux-core/config.DefaultRepoSlug=$($env:UMBRAMUX_REPO)"
    }

    go build -trimpath -buildvcs=false -ldflags="$ldflags" -o (Join-Path $tdir "umbramux$ext") ./cmd/umbramux
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    go build -trimpath -buildvcs=false -ldflags="$ldflags" -o (Join-Path $uiDir "um-ui$ext") ./cmd/um-ui
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    Copy-Item -Recurse -Force -Path "webui\assets\*" -Destination $uiAssetsDir

    go build -trimpath -buildvcs=false -ldflags="$ldflags" -o (Join-Path $coreDir "umbramux-core$ext") ./umbramux-core/cmd/umbramux-core
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    go build -trimpath -buildvcs=false -ldflags="$ldflags" -o (Join-Path $coreDir "umbramux-portd$ext") ./umbramux-core/cmd/umbramux-portd
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    if (Test-Path "templates\standard") {
        $tplDst = Join-Path $coreDir "templates\standard"
        New-Item -ItemType Directory -Force -Path $tplDst | Out-Null
        Copy-Item -Recurse -Force -Path "templates\standard\*" -Destination $tplDst
    }

    go build -trimpath -buildvcs=false -ldflags="$ldflags" -o (Join-Path $featDir "umbramux-features$ext") ./umbramux-features/cmd/umbramux-features
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    go build -trimpath -buildvcs=false -ldflags="$ldflags" -o (Join-Path $distRoot "umbramux-aio-$s$ext") ./cmd/umbramux-aio
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
}

Write-Host "Done! Modular component artifacts written to ./dist"
