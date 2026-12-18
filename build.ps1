$ErrorActionPreference = 'Stop'
$root = $PSScriptRoot

Push-Location $root
try {
    $match = Select-String -Path app.go -Pattern '^const AppVersion = "([0-9.]+)"$'
    if (-not $match) { throw 'AppVersion is missing from app.go.' }
    $version = $match.Matches[0].Groups[1].Value

    $gitExecPath = & git --exec-path
    if ($LASTEXITCODE -ne 0) { throw 'Git for Windows is required.' }
    $gitBash = Join-Path $gitExecPath '../../../bin/bash.exe'
    if (-not (Test-Path -LiteralPath $gitBash -PathType Leaf)) {
        throw 'Git Bash was not found in the Git for Windows installation on PATH.'
    }

    & $gitBash patches/go-client/apply.sh
    if ($LASTEXITCODE -ne 0) { throw 'Could not apply the desktop engine patch.' }

    $previousGoOS = $env:GOOS
    $previousGoArch = $env:GOARCH
    $previousCGO = $env:CGO_ENABLED
    try {
        $env:GOOS = 'windows'
        $env:GOARCH = 'amd64'
        $env:CGO_ENABLED = '0'
        Write-Host "[1/3] Building the Windows client"
        go -C go_client build -mod=readonly -trimpath -ldflags '-s -w' -o ../wdtt-client.exe .
        if ($LASTEXITCODE -ne 0) { throw 'The Windows client build failed.' }

        Write-Host "[2/3] Building the Linux VPS server"
        New-Item -ItemType Directory -Force -Path assets/server | Out-Null
        $env:GOOS = 'linux'
        go -C server_src build -mod=readonly -trimpath -ldflags '-s -w' -o ../assets/server/wdtt-server .
        if ($LASTEXITCODE -ne 0) { throw 'The VPS server build failed.' }
    } finally {
        $env:GOOS = $previousGoOS
        $env:GOARCH = $previousGoArch
        $env:CGO_ENABLED = $previousCGO
    }

    Write-Host "[3/3] Building WinDTT $version"
    $output = "WinDTT-v$version.exe"
    wails build -m -nosyncgomod -platform windows/amd64 -ldflags '-s -w' -o $output
    if ($LASTEXITCODE -ne 0) { throw 'The Wails build failed.' }
    Write-Host "Built build/bin/$output"
} finally {
    Pop-Location
}
