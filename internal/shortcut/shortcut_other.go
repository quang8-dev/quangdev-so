//go:build !windows

package shortcut

import "fmt"

// Ngoài Windows không có Desktop/Start Menu kiểu .lnk; bản build này
// chỉ để chạy test logic chọn vị trí/kiểm chứng/dự phòng và ghi .lnk.
func specialFolder(name string) (string, error) {
	return "", fmt.Errorf("shortcut %s chỉ hỗ trợ trên Windows", name)
}

func creators() []Creator {
	return []Creator{
		{Method: "ghi trực tiếp file .lnk", Create: WriteLNK},
	}
}
