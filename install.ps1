# Installe codable (Windows). ASCII only: Windows PowerShell 5.1 reads it without a BOM.
# CODABLE_VERSION, CODABLE_INSTALL_DIR, CODABLE_DOWNLOAD_URL: see install.sh.
& {
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue'
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

    $repo = '__REPO__'
    if ($env:CODABLE_DOWNLOAD_URL) {
        $base = $env:CODABLE_DOWNLOAD_URL
    } elseif ($repo -notlike '*/*') {
        throw 'Ce script se telecharge depuis une Release GitHub.'
    } elseif ($env:CODABLE_VERSION) {
        $base = "https://github.com/$repo/releases/download/v$($env:CODABLE_VERSION.TrimStart('v'))"
    } else {
        $base = "https://github.com/$repo/releases/latest/download"
    }

    $cpu = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
    switch ($cpu) {
        'AMD64' { $arch = 'amd64' }
        'ARM64' { $arch = 'arm64' }
        default { throw "Processeur non pris en charge : $cpu" }
    }
    $file = "codable_windows_$arch.exe"
    $dir = if ($env:CODABLE_INSTALL_DIR) { $env:CODABLE_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'codable' }

    $tmp = Join-Path ([IO.Path]::GetTempPath()) ([IO.Path]::GetRandomFileName())
    New-Item -ItemType Directory -Path $tmp | Out-Null
    try {
        Write-Host "Telechargement de $file..."
        $exe = Join-Path $tmp 'codable.exe'
        $sums = Join-Path $tmp 'checksums.txt'
        Invoke-WebRequest -UseBasicParsing "$base/$file" -OutFile $exe
        Invoke-WebRequest -UseBasicParsing "$base/checksums.txt" -OutFile $sums

        $want = $null
        foreach ($line in Get-Content $sums) {
            $parts = $line -split '\s+'
            if ($parts[1] -and $parts[1].TrimStart('*') -eq $file) { $want = $parts[0] }
        }
        $got = (Get-FileHash -Algorithm SHA256 $exe).Hash
        if (-not $want -or $want -ne $got) { throw "Empreinte incorrecte, rien n'est installe." }

        New-Item -ItemType Directory -Force -Path $dir | Out-Null
        Copy-Item -Force $exe (Join-Path $dir 'codable.exe')
    } finally {
        Remove-Item -Recurse -Force $tmp
    }

    $path = [Environment]::GetEnvironmentVariable('Path', 'User')
    if (($path -split ';') -notcontains $dir) {
        [Environment]::SetEnvironmentVariable('Path', (@($path, $dir) | Where-Object { $_ }) -join ';', 'User')
    }
    if (($env:Path -split ';') -notcontains $dir) { $env:Path = "$env:Path;$dir" }
    Write-Host "Installe : $dir\codable.exe"
    Write-Host 'Pour commencer : codable login'
}
