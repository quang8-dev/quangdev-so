//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

// showMessageBox hiện hộp thông báo Windows (MessageBoxW qua user32,
// không cgo) để lỗi tạo shortcut không chỉ nằm ở cửa sổ console đóng
// nhanh mà người dùng không kịp thấy.
func showMessageBox(title, text string) {
	user32 := syscall.NewLazyDLL("user32.dll")
	proc := user32.NewProc("MessageBoxW")
	t, err1 := syscall.UTF16PtrFromString(text)
	c, err2 := syscall.UTF16PtrFromString(title)
	if err1 != nil || err2 != nil {
		return
	}
	const mbOK = 0x00000000
	const mbIconWarning = 0x00000030
	_, _, _ = proc.Call(0,
		uintptr(unsafe.Pointer(t)),
		uintptr(unsafe.Pointer(c)),
		mbOK|mbIconWarning)
}
