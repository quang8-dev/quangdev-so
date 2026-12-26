// Package shortcut tạo shortcut Windows (.lnk) chắc chắn hơn cách cũ
// (chỉ gọi PowerShell một lần rồi tin là xong): thử lần lượt nhiều cách
// (PowerShell -ExecutionPolicy Bypass, VBScript qua cscript, ghi trực
// tiếp file .lnk), thử nhiều vị trí Desktop thật (thư mục hệ thống trả
// về — kể cả Desktop chuyển hướng OneDrive —, %USERPROFILE%\Desktop,
// Desktop OneDrive), và CHỈ coi là thành công khi kiểm chứng file .lnk
// tồn tại thật trên đĩa. Mọi lần thử đều được ghi lại để bộ cài báo rõ
// cho người dùng và ghi log thay vì im lặng.
package shortcut

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"
)

// Spec mô tả một shortcut cần tạo.
type Spec struct {
	Name        string // tên hiển thị, không kèm .lnk
	Target      string // đường dẫn exe đích
	WorkDir     string // thư mục làm việc
	IconPath    string // file .ico; trống = dùng icon của exe đích
	Description string
}

// Creator là một cách tạo file .lnk tại đường dẫn link.
type Creator struct {
	Method string
	Create func(link string, spec Spec) error
}

// Attempt ghi lại một lần thử (một cách ở một thư mục).
type Attempt struct {
	Method string
	Dir    string
	Path   string
	Err    error
}

// Result là kết quả tạo shortcut cho một thư mục đặc biệt
// ("Desktop" hoặc "Programs").
type Result struct {
	Folder   string
	Path     string // đường dẫn .lnk đã kiểm chứng tồn tại (nếu thành công)
	Method   string // cách đã tạo thành công
	Attempts []Attempt
	Err      error // nil khi thành công
}

// OK cho biết shortcut đã được tạo và kiểm chứng tồn tại thật.
func (r Result) OK() bool { return r.Err == nil && r.Path != "" }

// Summary tóm tắt tiếng Việt mọi lần thử, để in console / ghi log /
// hiện MessageBox khi thất bại.
func (r Result) Summary() string {
	var b strings.Builder
	if r.OK() {
		fmt.Fprintf(&b, "Đã tạo shortcut %s tại %s (cách: %s).", r.Folder, r.Path, r.Method)
		return b.String()
	}
	fmt.Fprintf(&b, "Không tạo được shortcut %s. Các lần thử:", r.Folder)
	for _, a := range r.Attempts {
		fmt.Fprintf(&b, "\n- [%s] %s: %v", a.Method, a.Path, a.Err)
	}
	return b.String()
}

// Verify kiểm chứng file shortcut tồn tại thật và không rỗng.
func Verify(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && !fi.IsDir() && fi.Size() > 0
}

// joinWin nối đường dẫn theo dấu phân cách của chính đường dẫn gốc
// (Windows dùng \), để logic chọn vị trí đúng cả khi test trên Linux
// với đường dẫn Windows mẫu.
func joinWin(base string, elems ...string) string {
	sep := string(filepath.Separator)
	if strings.Contains(base, `\`) {
		sep = `\`
	}
	parts := append([]string{strings.TrimRight(base, `/\`)}, elems...)
	return strings.Join(parts, sep)
}

func cleanWin(p string) string {
	if strings.Contains(p, `\`) {
		return strings.ReplaceAll(p, "/", `\`)
	}
	return filepath.Clean(p)
}

// CandidateDirs liệt kê các thư mục ứng viên cho "Desktop"/"Programs"
// theo thứ tự ưu tiên: thư mục hệ thống trả về trước (đúng Desktop thật
// kể cả khi OneDrive chuyển hướng), rồi các vị trí quen thuộc. Trùng lặp
// (không phân biệt hoa thường) bị loại. getenv tách ra để test được.
func CandidateDirs(folder, systemDir string, getenv func(string) string) []string {
	var raw []string
	if systemDir != "" {
		raw = append(raw, systemDir)
	}
	profile := getenv("USERPROFILE")
	switch folder {
	case "Desktop":
		if profile != "" {
			raw = append(raw, joinWin(profile, "Desktop"))
		}
		for _, env := range []string{"OneDrive", "OneDriveConsumer", "OneDriveCommercial"} {
			if v := getenv(env); v != "" {
				raw = append(raw, joinWin(v, "Desktop"))
			}
		}
		if profile != "" {
			raw = append(raw, joinWin(profile, "OneDrive", "Desktop"))
		}
	case "Programs":
		if app := getenv("APPDATA"); app != "" {
			raw = append(raw, joinWin(app, "Microsoft", "Windows", "Start Menu", "Programs"))
		}
		if profile != "" {
			raw = append(raw, joinWin(profile, "AppData", "Roaming", "Microsoft", "Windows", "Start Menu", "Programs"))
		}
	}
	seen := map[string]bool{}
	var out []string
	for _, d := range raw {
		d = cleanWin(d)
		key := strings.ToLower(d)
		if d == "." || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, d)
	}
	return out
}

// CreateInDirs thử tạo shortcut lần lượt ở từng thư mục ứng viên, mỗi
// thư mục thử các cách theo thứ tự, dừng ngay khi kiểm chứng được file
// .lnk tồn tại. Thư mục ứng viên đầu tiên (thư mục hệ thống) được tạo
// nếu chưa có; các thư mục dự phòng chỉ dùng khi đã tồn tại thật —
// không tự dựng một thư mục Desktop "ma" mà Windows không hiển thị.
func CreateInDirs(folder string, dirs []string, spec Spec, creators []Creator) Result {
	res := Result{Folder: folder}
	if len(dirs) == 0 {
		res.Err = fmt.Errorf("không xác định được thư mục %s của người dùng", folder)
		return res
	}
	if len(creators) == 0 {
		res.Err = fmt.Errorf("không có cách tạo shortcut nào khả dụng trên hệ điều hành này")
		return res
	}
	for i, dir := range dirs {
		if i == 0 {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				res.Attempts = append(res.Attempts, Attempt{
					Method: "tạo thư mục", Dir: dir,
					Path: filepath.Join(dir, spec.Name+".lnk"), Err: err,
				})
				continue
			}
		} else if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
			res.Attempts = append(res.Attempts, Attempt{
				Method: "bỏ qua thư mục không tồn tại", Dir: dir,
				Path: filepath.Join(dir, spec.Name+".lnk"),
				Err:  fmt.Errorf("thư mục không tồn tại"),
			})
			continue
		}
		link := filepath.Join(dir, spec.Name+".lnk")
		for _, c := range creators {
			err := c.Create(link, spec)
			if Verify(link) {
				// Có cách báo lỗi nhưng file vẫn được ghi (ví dụ
				// PowerShell thoát khác 0 sau khi Save): kiểm chứng
				// trên đĩa quyết định, không tin mã thoát.
				res.Path, res.Method = link, c.Method
				res.Attempts = append(res.Attempts, Attempt{Method: c.Method, Dir: dir, Path: link, Err: err})
				return res
			}
			if err == nil {
				err = fmt.Errorf("báo thành công nhưng không thấy file shortcut trên đĩa")
			}
			res.Attempts = append(res.Attempts, Attempt{Method: c.Method, Dir: dir, Path: link, Err: err})
		}
	}
	res.Err = fmt.Errorf("đã thử %d cách/vị trí mà không tạo được shortcut %s", len(res.Attempts), folder)
	return res
}

// Create tạo shortcut ở thư mục đặc biệt ("Desktop"/"Programs") của
// người dùng hiện tại bằng các cách của hệ điều hành đang chạy.
func Create(folder string, spec Spec) Result {
	systemDir, _ := specialFolder(folder) // lỗi ở đây: vẫn còn các vị trí dự phòng
	dirs := CandidateDirs(folder, systemDir, os.Getenv)
	return CreateInDirs(folder, dirs, spec, creators())
}

// Remove xóa shortcut khỏi mọi vị trí ứng viên (khi gỡ cài đặt).
func Remove(folder, name string) {
	systemDir, _ := specialFolder(folder)
	for _, dir := range CandidateDirs(folder, systemDir, os.Getenv) {
		_ = os.Remove(filepath.Join(dir, name+".lnk"))
	}
}

// IconLocation là giá trị IconLocation của WScript.Shell; trống nghĩa là
// shortcut dùng icon của chính exe đích.
func IconLocation(iconPath string) string {
	if iconPath == "" {
		return ""
	}
	return iconPath + ",0"
}

// ---------- Ghi trực tiếp file .lnk (MS-SHLLINK, tối thiểu) ----------
//
// Cách dự phòng cuối khi cả PowerShell lẫn cscript đều bị chặn. File gồm
// ShellLinkHeader + LinkInfo (đường dẫn đích) + StringData Unicode
// (mô tả, thư mục làm việc, icon). Đường dẫn đích trong LinkInfo là
// chuỗi ANSI như đặc tả; đường dẫn cài mặc định (%LOCALAPPDATA%) thường
// thuần ASCII nên mở đúng. Đây là dự phòng, hai cách qua WScript.Shell
// vẫn được thử trước.

const (
	flagHasLinkInfo     = 0x00000002
	flagHasName         = 0x00000004
	flagHasWorkingDir   = 0x00000010
	flagHasIconLocation = 0x00000040
	flagIsUnicode       = 0x00000080
)

func fileTime(t time.Time) uint64 {
	return uint64(t.Unix()+11644473600) * 10000000
}

func countedString(s string) []byte {
	u := utf16.Encode([]rune(s))
	buf := make([]byte, 2+2*len(u))
	binary.LittleEndian.PutUint16(buf, uint16(len(u)))
	for i, c := range u {
		binary.LittleEndian.PutUint16(buf[2+2*i:], c)
	}
	return buf
}

// buildLNK dựng nội dung file .lnk cho spec (tách ra để test cấu trúc).
func buildLNK(spec Spec) []byte {
	flags := uint32(flagHasLinkInfo | flagIsUnicode)
	if spec.Description != "" {
		flags |= flagHasName
	}
	if spec.WorkDir != "" {
		flags |= flagHasWorkingDir
	}
	if spec.IconPath != "" {
		flags |= flagHasIconLocation
	}

	// ShellLinkHeader (76 byte).
	hdr := make([]byte, 76)
	binary.LittleEndian.PutUint32(hdr[0:], 0x4C)
	// LinkCLSID 00021401-0000-0000-C000-000000000046 (lưu little-endian).
	copy(hdr[4:], []byte{
		0x01, 0x14, 0x02, 0x00, 0x00, 0x00, 0x00, 0x00,
		0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46,
	})
	binary.LittleEndian.PutUint32(hdr[20:], flags)
	now := fileTime(time.Now())
	binary.LittleEndian.PutUint64(hdr[28:], now) // CreationTime
	binary.LittleEndian.PutUint64(hdr[36:], now) // AccessTime
	binary.LittleEndian.PutUint64(hdr[44:], now) // WriteTime
	binary.LittleEndian.PutUint32(hdr[60:], 1)   // ShowCommand = SW_SHOWNORMAL

	// LinkInfo: VolumeID (ổ đĩa cố định, nhãn trống) + LocalBasePath.
	target := append([]byte(spec.Target), 0)
	volSize := 0x11 // 16 byte trường + nhãn trống 1 byte NUL
	localBaseOff := 0x1C + volSize
	suffixOff := localBaseOff + len(target)
	linkInfoSize := suffixOff + 1 // CommonPathSuffix trống
	li := make([]byte, linkInfoSize)
	binary.LittleEndian.PutUint32(li[0:], uint32(linkInfoSize))
	binary.LittleEndian.PutUint32(li[4:], 0x1C) // LinkInfoHeaderSize
	binary.LittleEndian.PutUint32(li[8:], 1)    // VolumeIDAndLocalBasePath
	binary.LittleEndian.PutUint32(li[12:], 0x1C)
	binary.LittleEndian.PutUint32(li[16:], uint32(localBaseOff))
	binary.LittleEndian.PutUint32(li[20:], 0) // không có CommonNetworkRelativeLink
	binary.LittleEndian.PutUint32(li[24:], uint32(suffixOff))
	vol := li[0x1C:]
	binary.LittleEndian.PutUint32(vol[0:], uint32(volSize))
	binary.LittleEndian.PutUint32(vol[4:], 3) // DRIVE_FIXED
	binary.LittleEndian.PutUint32(vol[12:], 0x10)
	copy(li[localBaseOff:], target)

	out := append(hdr, li...)
	// StringData theo thứ tự đặc tả: NAME, WORKING_DIR, ICON_LOCATION.
	if spec.Description != "" {
		out = append(out, countedString(spec.Description)...)
	}
	if spec.WorkDir != "" {
		out = append(out, countedString(spec.WorkDir)...)
	}
	if spec.IconPath != "" {
		out = append(out, countedString(spec.IconPath)...)
	}
	// ExtraData: khối kết thúc.
	out = append(out, 0, 0, 0, 0)
	return out
}

// WriteLNK ghi trực tiếp file .lnk xuống đĩa.
func WriteLNK(link string, spec Spec) error {
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		return err
	}
	return os.WriteFile(link, buildLNK(spec), 0o644)
}
