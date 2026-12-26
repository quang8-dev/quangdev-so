# Build QuangDevSo.exe + QuangDevSo-Setup.exe (Windows amd64) vao dist\.
# Bo cai MOT FILE DUY NHAT nhung tron bo: QuangDevSo.exe, icon/logo chua
# co, huong dan PDF + Markdown + hinh anh, README/BAT-DAU-O-DAY.
# Tai lieu huong dan lay tu $env:QUANGDEV_GUIDE_DIR (mac dinh ..\your_files
# canh thu muc du an); thieu tai lieu thi dung build.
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
    $guideDir = $env:QUANGDEV_GUIDE_DIR
    if (-not $guideDir) { $guideDir = "..\your_files" }
    foreach ($f in @("Huong-dan-cai-dat-va-su-dung-QuangDevSo-chi-tiet.pdf",
                     "Huong-dan-cai-dat-va-su-dung-QuangDevSo-chi-tiet.md",
                     "quangdev-so-logo-chua-co.png")) {
        if (-not (Test-Path (Join-Path $guideDir $f))) { throw "Thieu tai lieu huong dan $guideDir\$f (dat QUANGDEV_GUIDE_DIR neu de noi khac)" }
    }
    if (-not (Test-Path (Join-Path $guideDir "huong-dan-quangdev-so-images"))) { throw "Thieu thu muc hinh anh huong dan" }
    Copy-Item dist\QuangDevSo.exe cmd\setup\payload\
    if (Test-Path "assets\quangdev-so.ico") {
        Copy-Item assets\quangdev-so.ico cmd\setup\payload\QuangDevSo.ico
    }
    New-Item -ItemType Directory -Force cmd\setup\payload\docs\Huong-dan | Out-Null
    Copy-Item (Join-Path $guideDir "Huong-dan-cai-dat-va-su-dung-QuangDevSo-chi-tiet.pdf") cmd\setup\payload\docs\Huong-dan\
    Copy-Item (Join-Path $guideDir "Huong-dan-cai-dat-va-su-dung-QuangDevSo-chi-tiet.md") cmd\setup\payload\docs\Huong-dan\
    Copy-Item (Join-Path $guideDir "quangdev-so-logo-chua-co.png") cmd\setup\payload\docs\Huong-dan\
    Copy-Item -Recurse (Join-Path $guideDir "huong-dan-quangdev-so-images") cmd\setup\payload\docs\Huong-dan\
    Copy-Item README.md cmd\setup\payload\docs\README.md
    @"
QuangDev So - bat dau o day
===========================

1. Bam dup shortcut "QuangDev So" tren Desktop de mo phan mem.
2. Bam dup shortcut "Huong dan QuangDev So" tren Desktop de doc huong dan PDF.
3. Dung xong bam nut "Thoat phan mem" o goc phai giao dien de dong han.
"@ | Set-Content -Encoding UTF8 cmd\setup\payload\docs\BAT-DAU-O-DAY.txt
    go build -trimpath -ldflags="-s -w" -o dist\QuangDevSo-Setup.exe .\cmd\setup
    if ($LASTEXITCODE -ne 0) { throw "build QuangDevSo-Setup.exe that bai" }
} finally {
    Remove-Item -ErrorAction SilentlyContinue cmd\setup\payload\QuangDevSo.exe
    Remove-Item -ErrorAction SilentlyContinue cmd\setup\payload\QuangDevSo.ico
    Remove-Item -Recurse -ErrorAction SilentlyContinue cmd\setup\payload\docs
}
Write-Host "Da build dist\QuangDevSo.exe va dist\QuangDevSo-Setup.exe"
Write-Host "Ky so (khi da co chung thu): xem scripts\sign-windows.ps1 va RELEASE.md"
