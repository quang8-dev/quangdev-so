//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Tạo shortcut nằm ở internal/shortcut (nhiều cách dự phòng + kiểm
// chứng file .lnk tồn tại + nhiều vị trí Desktop kể cả OneDrive).

// Mục gỡ cài đặt cho người dùng hiện tại (HKCU — không cần Admin), hiện
// trong Settings -> Apps như phần mềm chuyên nghiệp.
const uninstallRegKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\QuangDevSo`

func regAdd(name, value string) error {
	return exec.Command("reg", "add", uninstallRegKey, "/v", name, "/t", "REG_SZ", "/d", value, "/f").Run()
}

func registerUninstall(dir, iconPath string) error {
	uninst := filepath.Join(dir, uninstName)
	displayIcon := iconPath
	if displayIcon == "" {
		displayIcon = filepath.Join(dir, exeName)
	}
	entries := []struct{ name, value string }{
		{"DisplayName", appName},
		{"DisplayVersion", setupVersion},
		{"Publisher", "QuangDev"},
		{"InstallLocation", dir},
		{"DisplayIcon", displayIcon},
		{"UninstallString", `"` + uninst + `" /uninstall`},
		{"QuietUninstallString", `"` + uninst + `" /uninstall /silent`},
	}
	for _, e := range entries {
		if err := regAdd(e.name, e.value); err != nil {
			return err
		}
	}
	for _, name := range []string{"NoModify", "NoRepair"} {
		_ = exec.Command("reg", "add", uninstallRegKey, "/v", name,
			"/t", "REG_DWORD", "/d", "1", "/f").Run()
	}
	// EstimatedSize (KB) là REG_DWORD, chỉ để Settings hiển thị dung lượng.
	if fi, err := os.Stat(filepath.Join(dir, exeName)); err == nil {
		_ = exec.Command("reg", "add", uninstallRegKey, "/v", "EstimatedSize",
			"/t", "REG_DWORD", "/d", fmt.Sprint(fi.Size()/1024), "/f").Run()
	}
	return nil
}

func unregisterUninstall() {
	_ = exec.Command("reg", "delete", uninstallRegKey, "/f").Run()
}

// scheduleSelfDelete removes the copied uninstaller (and the install dir
// if it becomes empty) after this process exits. Data kept by uninstall
// keeps the directory non-empty, so it survives.
func scheduleSelfDelete(uninstaller, dir string) {
	self, _ := os.Executable()
	if !strings.EqualFold(self, uninstaller) {
		_ = os.Remove(uninstaller)
		return
	}
	cmd := exec.Command("cmd", "/C",
		"ping -n 3 127.0.0.1 >nul & del /q \""+uninstaller+"\" & rmdir \""+dir+"\" 2>nul")
	_ = cmd.Start()
}
