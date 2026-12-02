param([switch]$Diagnostics)

$ErrorActionPreference = 'Stop'

$originalPath = $env:Path
$originalCgo = $env:CGO_ENABLED
$originalGoOS = $env:GOOS
$originalGoArch = $env:GOARCH

Push-Location -LiteralPath $PSScriptRoot
try {
    if (-not (Get-Command go -CommandType Application -ErrorAction SilentlyContinue)) {
        $registeredPaths = @(
            [Environment]::GetEnvironmentVariable('Path', 'Machine')
            [Environment]::GetEnvironmentVariable('Path', 'User')
            $env:Path
        )
        $env:Path = $registeredPaths -join [IO.Path]::PathSeparator
    }
    if (-not (Get-Command go -CommandType Application -ErrorAction SilentlyContinue)) {
        throw 'Go was not found on PATH. Install Go 1.27 or later.'
    }

    $env:CGO_ENABLED = '0'
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    go test ./...
    if ($LASTEXITCODE -ne 0) { throw "go test failed (exit $LASTEXITCODE)." }

    go vet ./...
    if ($LASTEXITCODE -ne 0) { throw "go vet failed (exit $LASTEXITCODE)." }

    go build -trimpath -ldflags='-s -w -H=windowsgui' -o KeyMeter.exe ./cmd/keymeter
    if ($LASTEXITCODE -ne 0) {
        throw "go build failed (exit $LASTEXITCODE). If KeyMeter is running, quit it before rebuilding."
    }

    $launch = @{
        FilePath = Join-Path $PSScriptRoot 'KeyMeter.exe'
        WorkingDirectory = $PSScriptRoot
    }
    if ($Diagnostics) {
        $launch.ArgumentList = '--diagnostics'
    }
    Start-Process @launch
} finally {
    $env:Path = $originalPath
    $env:CGO_ENABLED = $originalCgo
    $env:GOOS = $originalGoOS
    $env:GOARCH = $originalGoArch
    Pop-Location
}
