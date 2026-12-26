//go:build !windows

package main

import "fmt"

// showMessageBox trên hệ không phải Windows: in ra console + log.
func showMessageBox(title, text string) {
	fmt.Println(title + ": " + text)
	startupLog("Thông báo: %s — %s", title, text)
}
