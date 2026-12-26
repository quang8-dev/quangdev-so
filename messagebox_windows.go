//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

// showMessageBox hiện hộp thông báo Windows (MessageBoxW qua user32,
// không cgo) để lỗi khởi động không còn thoát im lặng vì exe GUI
// không có cửa sổ console.
func showMessageBox(title, text string) {
	user32 := syscall.NewLazyDLL("user32.dll")
	proc := user32.NewProc("MessageBoxW")
	t, err1 := syscall.UTF16PtrFromString(text)
	c, err2 := syscall.UTF16PtrFromString(title)
	if err1 != nil || err2 != nil {
		return
	}
	const mbOK = 0x00000000
	const mbIconInformation = 0x00000040
	_, _, _ = proc.Call(0,
		uintptr(unsafe.Pointer(t)),
		uintptr(unsafe.Pointer(c)),
		mbOK|mbIconInformation)
}
