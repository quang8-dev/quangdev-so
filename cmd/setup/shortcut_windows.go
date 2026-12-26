//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// specialFolder resolves Desktop / Programs (Start Menu) for the current
// user via PowerShell, honoring OneDrive-redirected folders.
func specialFolder(name string) (string, error) {
	out, err := exec.Command("powershell", "-NoProfile", "-Command",
		"[Environment]::GetFolderPath('"+name+"')").Output()
	if err != nil {
		return "", err
	}
	p := strings.TrimSpace(string(out))
	if p == "" {
		return "", fmt.Errorf("không tìm được thư mục %s", name)
	}
	return p, nil
}

func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// shortcutIconLocation is the WScript.Shell IconLocation value; empty
// means the shortcut uses the exe's own icon (chùa cổ, embedded via syso).
func shortcutIconLocation(iconPath string) string {
	if iconPath == "" {
		return ""
	}
	return iconPath + ",0"
}

// createShortcut makes a .lnk; iconPath (the installed QuangDevSo.ico,
// chùa cổ) becomes the shortcut icon.
func createShortcut(folder, name, target, workDir, iconPath string) error {
	dir, err := specialFolder(folder)
	if err != nil {
		return err
	}
	link := filepath.Join(dir, name+".lnk")
	script := "$s=(New-Object -ComObject WScript.Shell).CreateShortcut(" + psQuote(link) + ");" +
		"$s.TargetPath=" + psQuote(target) + ";" +
		"$s.WorkingDirectory=" + psQuote(workDir) + ";" +
		"$s.Description=" + psQuote(appName+" — phần mềm viết sớ song ngữ Hán–Việt") + ";"
	if loc := shortcutIconLocation(iconPath); loc != "" {
		script += "$s.IconLocation=" + psQuote(loc) + ";"
	}
	script += "$s.Save()"
	return exec.Command("powershell", "-NoProfile", "-Command", script).Run()
}

func removeShortcut(folder, name string) {
	if dir, err := specialFolder(folder); err == nil {
		_ = os.Remove(filepath.Join(dir, name+".lnk"))
	}
}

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
