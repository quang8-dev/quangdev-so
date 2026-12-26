package shortcut

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestCandidateDirsDesktopOneDrive(t *testing.T) {
	env := map[string]string{
		"USERPROFILE":        `C:\Users\Phung`,
		"OneDrive":           `C:\Users\Phung\OneDrive`,
		"OneDriveCommercial": `C:\Users\Phung\OneDrive - CongTy`,
	}
	getenv := func(k string) string { return env[k] }
	// Desktop hệ thống đã chuyển hướng OneDrive: phải đứng đầu, và
	// %USERPROFILE%\Desktop vẫn là ứng viên dự phòng.
	dirs := CandidateDirs("Desktop", `C:\Users\Phung\OneDrive\Desktop`, getenv)
	want := []string{
		`C:\Users\Phung\OneDrive\Desktop`,
		`C:\Users\Phung\Desktop`,
		`C:\Users\Phung\OneDrive - CongTy\Desktop`,
	}
	if strings.Join(dirs, "|") != strings.Join(want, "|") {
		t.Fatalf("CandidateDirs Desktop = %v, muốn %v", dirs, want)
	}
}

func TestCandidateDirsProgramsAndDedupe(t *testing.T) {
	env := map[string]string{
		"USERPROFILE": `C:\Users\Phung`,
		"APPDATA":     `C:\Users\Phung\AppData\Roaming`,
	}
	getenv := func(k string) string { return env[k] }
	sys := `C:\Users\Phung\AppData\Roaming\Microsoft\Windows\Start Menu\Programs`
	dirs := CandidateDirs("Programs", sys, getenv)
	if len(dirs) != 1 || dirs[0] != sys {
		t.Fatalf("CandidateDirs Programs phải khử trùng lặp, được %v", dirs)
	}
	// Không có thư mục hệ thống: vẫn còn vị trí dự phòng theo APPDATA.
	dirs = CandidateDirs("Programs", "", getenv)
	if len(dirs) != 1 || dirs[0] != sys {
		t.Fatalf("CandidateDirs Programs dự phòng = %v", dirs)
	}
}

func TestCreateInDirsFallbackOrderAndVerify(t *testing.T) {
	dir := t.TempDir()
	spec := Spec{Name: "QuangDev Sớ", Target: filepath.Join(dir, "QuangDevSo.exe"), WorkDir: dir}
	var order []string
	creators := []Creator{
		{Method: "PowerShell", Create: func(link string, s Spec) error {
			order = append(order, "PowerShell")
			return errors.New("bị chặn bởi chính sách")
		}},
		{Method: "VBScript (cscript)", Create: func(link string, s Spec) error {
			order = append(order, "VBScript")
			return nil // báo thành công nhưng không ghi file: phải bị kiểm chứng loại
		}},
		{Method: "ghi trực tiếp file .lnk", Create: func(link string, s Spec) error {
			order = append(order, "LNK")
			return WriteLNK(link, s)
		}},
	}
	res := CreateInDirs("Desktop", []string{dir}, spec, creators)
	if !res.OK() {
		t.Fatalf("phải thành công bằng cách ghi trực tiếp .lnk: %s", res.Summary())
	}
	if res.Method != "ghi trực tiếp file .lnk" || !Verify(res.Path) {
		t.Fatalf("kết quả sai: %+v", res)
	}
	if strings.Join(order, ",") != "PowerShell,VBScript,LNK" {
		t.Fatalf("thứ tự dự phòng sai: %v", order)
	}
	if len(res.Attempts) != 3 {
		t.Fatalf("phải ghi lại đủ 3 lần thử, được %d", len(res.Attempts))
	}
}

func TestCreateInDirsNextDirAndSkipMissing(t *testing.T) {
	base := t.TempDir()
	first := filepath.Join(base, "desktop-he-thong")
	second := filepath.Join(base, "OneDrive", "Desktop")
	missing := filepath.Join(base, "khong-ton-tai")
	if err := os.MkdirAll(second, 0o755); err != nil {
		t.Fatal(err)
	}
	spec := Spec{Name: "QuangDev Sớ", Target: `C:\QuangDevSo\QuangDevSo.exe`}
	failInFirst := Creator{Method: "PowerShell", Create: func(link string, s Spec) error {
		if strings.HasPrefix(link, first) {
			return errors.New("không ghi được")
		}
		return WriteLNK(link, s)
	}}
	res := CreateInDirs("Desktop", []string{first, missing, second}, spec, []Creator{failInFirst})
	if !res.OK() || filepath.Dir(res.Path) != second {
		t.Fatalf("phải chuyển sang thư mục Desktop dự phòng tồn tại: %s", res.Summary())
	}
	// Thư mục dự phòng không tồn tại không được tự dựng thành Desktop ma.
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatal("không được tạo thư mục Desktop dự phòng không tồn tại")
	}
}

func TestCreateInDirsAllFailReportsAttempts(t *testing.T) {
	dir := t.TempDir()
	spec := Spec{Name: "QuangDev Sớ", Target: `C:\QuangDevSo\QuangDevSo.exe`}
	creators := []Creator{
		{Method: "PowerShell", Create: func(string, Spec) error { return errors.New("chặn") }},
		{Method: "rỗng", Create: func(link string, s Spec) error {
			return os.WriteFile(link, nil, 0o644) // file 0 byte: kiểm chứng phải loại
		}},
	}
	res := CreateInDirs("Desktop", []string{dir}, spec, creators)
	if res.OK() || res.Err == nil {
		t.Fatalf("mọi cách đều hỏng thì phải báo lỗi: %+v", res)
	}
	if !strings.Contains(res.Summary(), "PowerShell") {
		t.Fatalf("tóm tắt phải liệt kê lần thử: %s", res.Summary())
	}
}

func TestBuildLNKStructure(t *testing.T) {
	spec := Spec{
		Name: "QuangDev Sớ", Target: `C:\Users\Phung\AppData\Local\QuangDevSo\QuangDevSo.exe`,
		WorkDir:     `C:\Users\Phung\AppData\Local\QuangDevSo`,
		IconPath:    `C:\Users\Phung\AppData\Local\QuangDevSo\QuangDevSo.ico`,
		Description: "QuangDev Sớ — phần mềm viết sớ",
	}
	b := buildLNK(spec)
	if len(b) < 76 || binary.LittleEndian.Uint32(b[0:]) != 0x4C {
		t.Fatal("ShellLinkHeader sai")
	}
	flags := binary.LittleEndian.Uint32(b[20:])
	for _, f := range []uint32{flagHasLinkInfo, flagHasName, flagHasWorkingDir, flagHasIconLocation, flagIsUnicode} {
		if flags&f == 0 {
			t.Fatalf("thiếu LinkFlag %#x trong %#x", f, flags)
		}
	}
	li := b[76:]
	liSize := int(binary.LittleEndian.Uint32(li[0:]))
	localBaseOff := int(binary.LittleEndian.Uint32(li[16:]))
	target := strings.TrimRight(string(li[localBaseOff:liSize]), "\x00")
	if !strings.HasPrefix(target, spec.Target) {
		t.Fatalf("LocalBasePath sai: %q", target)
	}
	// StringData Unicode sau LinkInfo: mô tả, thư mục làm việc, icon.
	rest := b[76+liSize:]
	readCounted := func() string {
		n := int(binary.LittleEndian.Uint16(rest))
		u := make([]uint16, n)
		for i := range u {
			u[i] = binary.LittleEndian.Uint16(rest[2+2*i:])
		}
		rest = rest[2+2*n:]
		return string(utf16.Decode(u))
	}
	if got := readCounted(); got != spec.Description {
		t.Fatalf("mô tả trong .lnk sai: %q", got)
	}
	if got := readCounted(); got != spec.WorkDir {
		t.Fatalf("thư mục làm việc trong .lnk sai: %q", got)
	}
	if got := readCounted(); got != spec.IconPath {
		t.Fatalf("icon trong .lnk sai: %q", got)
	}
	if len(rest) != 4 || binary.LittleEndian.Uint32(rest) != 0 {
		t.Fatal("thiếu khối ExtraData kết thúc")
	}
}
