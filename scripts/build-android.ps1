$ErrorActionPreference = "Stop"

$RepoRoot = Split-Path -Parent $PSScriptRoot
Set-Location $RepoRoot

if (-not $env:JAVA_HOME -or -not (Test-Path (Join-Path $env:JAVA_HOME "release")) -or (Get-Content (Join-Path $env:JAVA_HOME "release") | Select-String 'JAVA_VERSION="17\.').Count -eq 0) {
    $candidates = @(
        "D:\Corretto\jdk17.0.13_11",
        "C:\Program Files\Eclipse Adoptium\jdk-17*",
        "C:\Program Files\Java\jdk-17*"
    )
    foreach ($pat in $candidates) {
        $match = Get-Item $pat -ErrorAction SilentlyContinue | Select-Object -First 1
        if ($match) {
            $env:JAVA_HOME = $match.FullName
            break
        }
    }
}

if (-not $env:JAVA_HOME) {
    throw "JDK 17 not found. Set JAVA_HOME to a JDK 17 installation."
}

$env:PATH = "$env:JAVA_HOME\bin;$env:PATH"
Write-Host "Using JAVA_HOME=$env:JAVA_HOME"
go tool mygo build -platform android/arm64
