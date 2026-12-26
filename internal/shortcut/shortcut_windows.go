//go:build windows

package shortcut

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// specialFolder lấy thư mục Desktop/Programs thật của người dùng hiện
// tại. Đọc registry User Shell Folders trước (đúng cả khi Desktop được
// OneDrive chuyển hướng, không phụ thuộc PowerShell), PowerShell
// GetFolderPath làm dự phòng.
func specialFolder(name string) (string, error) {
	if p, err := shellFolderFromRegistry(name); err == nil && p != "" {
		return p, nil
	}
	out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive",
		"-ExecutionPolicy", "Bypass", "-Command",
		"[Environment]::GetFolderPath('"+name+"')").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("không tìm được thư mục %s: %v (%s)", name, err, strings.TrimSpace(string(out)))
	}
	p := strings.TrimSpace(string(out))
	if p == "" {
		return "", fmt.Errorf("không tìm được thư mục %s", name)
	}
	return p, nil
}

func shellFolderFromRegistry(name string) (string, error) {
	out, err := exec.Command("reg", "query",
		`HKCU\Software\Microsoft\Windows\CurrentVersion\Explorer\User Shell Folders`,
		"/v", name).CombinedOutput()
	if err != nil {
		return "", err
	}
	// Dòng kết quả dạng: "    Desktop    REG_EXPAND_SZ    %USERPROFILE%\Desktop"
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 3 && strings.EqualFold(fields[0], name) &&
			strings.HasPrefix(strings.ToUpper(fields[1]), "REG_") {
			// Đường dẫn có thể chứa khoảng trắng: lấy phần sau kiểu dữ liệu.
			idx := strings.Index(line, fields[1])
			p := strings.TrimSpace(line[idx+len(fields[1]):])
			return expandPercentEnv(p), nil
		}
	}
	return "", fmt.Errorf("registry không có mục %s", name)
}

// expandPercentEnv mở rộng các biến %VAR% trong đường dẫn registry.
func expandPercentEnv(p string) string {
	for {
		start := strings.Index(p, "%")
		if start < 0 {
			return p
		}
		end := strings.Index(p[start+1:], "%")
		if end < 0 {
			return p
		}
		name := p[start+1 : start+1+end]
		p = p[:start] + os.Getenv(name) + p[start+1+end+1:]
	}
}

func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// createViaPowerShell tạo shortcut bằng WScript.Shell qua PowerShell,
// kèm -ExecutionPolicy Bypass để chính sách thực thi không chặn.
func createViaPowerShell(link string, spec Spec) error {
	script := "$s=(New-Object -ComObject WScript.Shell).CreateShortcut(" + psQuote(link) + ");" +
		"$s.TargetPath=" + psQuote(spec.Target) + ";" +
		"$s.WorkingDirectory=" + psQuote(spec.WorkDir) + ";" +
		"$s.Description=" + psQuote(spec.Description) + ";"
	if loc := IconLocation(spec.IconPath); loc != "" {
		script += "$s.IconLocation=" + psQuote(loc) + ";"
	}
	script += "$s.Save()"
	out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive",
		"-ExecutionPolicy", "Bypass", "-Command", script).CombinedOutput()
	if err != nil {
		return fmt.Errorf("PowerShell lỗi: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func vbsQuote(s string) string { return "\"" + strings.ReplaceAll(s, "\"", "\"\"") + "\"" }

// createViaVBScript tạo shortcut bằng VBScript chạy qua cscript — dự
// phòng khi PowerShell bị chặn bởi chính sách/antivirus.
func createViaVBScript(link string, spec Spec) error {
	var b strings.Builder
	b.WriteString("Set s = CreateObject(\"WScript.Shell\").CreateShortcut(" + vbsQuote(link) + ")\r\n")
	b.WriteString("s.TargetPath = " + vbsQuote(spec.Target) + "\r\n")
	b.WriteString("s.WorkingDirectory = " + vbsQuote(spec.WorkDir) + "\r\n")
	b.WriteString("s.Description = " + vbsQuote(spec.Description) + "\r\n")
	if loc := IconLocation(spec.IconPath); loc != "" {
		b.WriteString("s.IconLocation = " + vbsQuote(loc) + "\r\n")
	}
	b.WriteString("s.Save\r\n")

	tmp, err := os.CreateTemp("", "quangdev-so-shortcut-*.vbs")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	// VBScript đọc file theo codepage hệ thống; ghi UTF-16LE kèm BOM để
	// đường dẫn/mô tả tiếng Việt không bị hỏng chữ.
	if _, err := tmp.Write(utf16LEWithBOM(b.String())); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	out, err := exec.Command("cscript", "//nologo", tmpName).CombinedOutput()
	if err != nil {
		return fmt.Errorf("cscript lỗi: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func utf16LEWithBOM(s string) []byte {
	out := []byte{0xFF, 0xFE}
	for _, r := range s {
		if r > 0xFFFF {
			r -= 0x10000
			hi, lo := 0xD800+(r>>10), 0xDC00+(r&0x3FF)
			out = append(out, byte(hi), byte(hi>>8), byte(lo), byte(lo>>8))
			continue
		}
		out = append(out, byte(r), byte(r>>8))
	}
	return out
}

// creators: thứ tự dự phòng PowerShell → VBScript → ghi trực tiếp .lnk.
func creators() []Creator {
	return []Creator{
		{Method: "PowerShell", Create: createViaPowerShell},
		{Method: "VBScript (cscript)", Create: createViaVBScript},
		{Method: "ghi trực tiếp file .lnk", Create: WriteLNK},
	}
}
