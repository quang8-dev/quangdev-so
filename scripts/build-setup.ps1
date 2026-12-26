# Build QuangDevSo.exe + QuangDevSo-Setup.exe (Windows amd64) vao dist\.
# Bo cai nhung kem QuangDevSo.exe va icon chua co (assets\quangdev-so.ico).
# Chay tu thu muc goc du an:  powershell -ExecutionPolicy Bypass -File scripts\build-setup.ps1
# (Ghi chu khong dau de tranh loi ma hoa khi chay tren Windows PowerShell 5.1.)
$ErrorActionPreference = "Stop"
Set-Location (Join-Path $PSScriptRoot "..")

if (-not (Test-Path "assets\admin_key.enc.json") -or -not (Test-Path "assets\public_key.txt")) {
    Write-Host "Thieu assets\admin_key.enc.json hoac assets\public_key.txt"
    Write-Host "Xem RELEASE.md: tao khoa bang cmd\keysetup (khoa chinh thuc chi tao"
    Write-Host "khi Phung chot, bang mat khau that qua kenh bao mat)."
    exit 1
}

New-Item -ItemType Directory -Force dist | Out-Null
$env:GOOS = "windows"; $env:GOARCH = "amd64"; $env:CGO_ENABLED = "0"
try {
    # QUANGDEV_SKIP_APP_BUILD=1: dung dist\QuangDevSo.exe co san (vi du da
    # ky so) de nhung vao bo cai, khong build lai lam mat chu ky.
    if ($env:QUANGDEV_SKIP_APP_BUILD -eq "1") {
        if (-not (Test-Path "dist\QuangDevSo.exe")) { throw "Thieu dist\QuangDevSo.exe de nhung vao bo cai" }
        Write-Host "Dung dist\QuangDevSo.exe co san (khong build lai)"
    } else {
        go build -trimpath -ldflags="-s -w -H=windowsgui" -o dist\QuangDevSo.exe .
        if ($LASTEXITCODE -ne 0) { throw "build QuangDevSo.exe that bai" }
    }
    Copy-Item dist\QuangDevSo.exe cmd\setup\payload\
    if (Test-Path "assets\quangdev-so.ico") {
        Copy-Item assets\quangdev-so.ico cmd\setup\payload\QuangDevSo.ico
    }
    go build -trimpath -ldflags="-s -w" -o dist\QuangDevSo-Setup.exe .\cmd\setup
    if ($LASTEXITCODE -ne 0) { throw "build QuangDevSo-Setup.exe that bai" }
} finally {
    Remove-Item -ErrorAction SilentlyContinue cmd\setup\payload\QuangDevSo.exe
    Remove-Item -ErrorAction SilentlyContinue cmd\setup\payload\QuangDevSo.ico
}
Write-Host "Da build dist\QuangDevSo.exe va dist\QuangDevSo-Setup.exe"
Write-Host "Ky so (khi da co chung thu): xem scripts\sign-windows.ps1 va RELEASE.md"
