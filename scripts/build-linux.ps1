# Build the Linux binary (embedded eBPF objects) from Windows.
# Usage: powershell -File scripts/build-linux.ps1
$ErrorActionPreference = "Stop"
$go = "C:\Users\39578\.local\lib\go\bin\go.exe"
$env:GOOS = "linux"
$env:GOARCH = "amd64"
try {
    & $go build -o bin/ecapture-study-linux .
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    Write-Output "LINUX BUILD OK"
} finally {
    Remove-Item Env:GOOS -ErrorAction SilentlyContinue
    Remove-Item Env:GOARCH -ErrorAction SilentlyContinue
}
