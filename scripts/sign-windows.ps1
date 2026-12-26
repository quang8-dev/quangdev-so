# Ky so (Authenticode) cho QuangDevSo.exe va QuangDevSo-Setup.exe bang
# signtool cua Windows SDK. Script san dung khi Phung da co chung thu ky
# so (code signing certificate); script KHONG chua chung thu hay mat khau,
# KHONG tu mua chung thu.
#
# Cach dung (PowerShell, tai thu muc goc du an, sau khi build):
#
#   # Cach 1: file .pfx + mat khau qua bien moi truong (khuyen nghi:
#   # khong ghi mat khau vao lenh de tranh luu trong lich su PowerShell)
#   $env:QUANGDEV_CERT_PATH = "D:\chung-thu\quangdev.pfx"
#   $env:QUANGDEV_CERT_PASSWORD = "<mat khau file pfx>"   # chi dat trong phien nay
#   powershell -ExecutionPolicy Bypass -File scripts\sign-windows.ps1
#   Remove-Item Env:QUANGDEV_CERT_PASSWORD
#
#   # Cach 2: chung thu da cai trong Windows Certificate Store
#   # (chung thu EV tren USB token thuong dung cach nay)
#   $env:QUANGDEV_CERT_THUMBPRINT = "<thumbprint chung thu>"
#   powershell -ExecutionPolicy Bypass -File scripts\sign-windows.ps1
#
#   # Ky file khac / chi kiem tra chu ky:
#   ...\sign-windows.ps1 -Files dist\QuangDevSo-Setup.exe
#   ...\sign-windows.ps1 -VerifyOnly
#
# Bien moi truong tuy chon:
#   QUANGDEV_TIMESTAMP_URL  may chu dong dau thoi gian (mac dinh DigiCert)
#   SIGNTOOL_PATH           duong dan signtool.exe neu khong tim thay tu dong
#
# Luu y:
# - Phai ky CA HAI file: QuangDevSo.exe truoc khi build bo cai (de ban
#   nhung trong Setup cung co chu ky), roi ky QuangDevSo-Setup.exe.
#   Quy trinh day du o RELEASE.md.
# - Dong dau thoi gian (timestamp) giup chu ky con hieu luc sau khi
#   chung thu het han.
# - Khong commit file .pfx, mat khau hay thumbprint rieng tu len GitHub.
# (Ghi chu khong dau de tranh loi ma hoa tren Windows PowerShell 5.1.)
param(
    [string[]]$Files = @("dist\QuangDevSo.exe", "dist\QuangDevSo-Setup.exe"),
    [switch]$VerifyOnly
)
$ErrorActionPreference = "Stop"
Set-Location (Join-Path $PSScriptRoot "..")

function Find-SignTool {
    if ($env:SIGNTOOL_PATH -and (Test-Path $env:SIGNTOOL_PATH)) { return $env:SIGNTOOL_PATH }
    $cmd = Get-Command signtool.exe -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    $kits = "${env:ProgramFiles(x86)}\Windows Kits\10\bin"
    if (Test-Path $kits) {
        $found = Get-ChildItem $kits -Recurse -Filter signtool.exe -ErrorAction SilentlyContinue |
            Where-Object { $_.FullName -match "\\x64\\" } |
            Sort-Object FullName -Descending | Select-Object -First 1
        if ($found) { return $found.FullName }
    }
    throw "Khong tim thay signtool.exe. Cai Windows SDK (https://developer.microsoft.com/windows/downloads/windows-sdk/) hoac dat bien SIGNTOOL_PATH."
}

$signtool = Find-SignTool
Write-Host "signtool: $signtool"

foreach ($f in $Files) {
    if (-not (Test-Path $f)) {
        throw "Khong thay file $f - build truoc bang scripts\build-setup.ps1 (xem RELEASE.md)."
    }
}

if (-not $VerifyOnly) {
    $timestamp = $env:QUANGDEV_TIMESTAMP_URL
    if (-not $timestamp) { $timestamp = "http://timestamp.digicert.com" }

    $certArgs = @()
    if ($env:QUANGDEV_CERT_THUMBPRINT) {
        # Chung thu trong Certificate Store / USB token.
        $certArgs = @("/sha1", $env:QUANGDEV_CERT_THUMBPRINT)
    } elseif ($env:QUANGDEV_CERT_PATH) {
        if (-not (Test-Path $env:QUANGDEV_CERT_PATH)) {
            throw "Khong thay file chung thu: $($env:QUANGDEV_CERT_PATH)"
        }
        $certArgs = @("/f", $env:QUANGDEV_CERT_PATH)
        if ($env:QUANGDEV_CERT_PASSWORD) {
            $certArgs += @("/p", $env:QUANGDEV_CERT_PASSWORD)
        }
    } else {
        throw "Chua co chung thu: dat QUANGDEV_CERT_PATH (+ QUANGDEV_CERT_PASSWORD) hoac QUANGDEV_CERT_THUMBPRINT. Xem ghi chu dau script va RELEASE.md."
    }

    foreach ($f in $Files) {
        Write-Host "Dang ky: $f"
        & $signtool sign /fd SHA256 /tr $timestamp /td SHA256 @certArgs $f
        if ($LASTEXITCODE -ne 0) { throw "Ky so that bai: $f" }
    }
}

foreach ($f in $Files) {
    Write-Host "Kiem tra chu ky: $f"
    & $signtool verify /pa /v $f
    if ($LASTEXITCODE -ne 0) { throw "Chu ky khong hop le: $f" }
}
Write-Host "Xong: da ky va kiem tra chu ky cho $($Files -join ', ')"
