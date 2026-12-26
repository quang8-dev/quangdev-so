//go:build !windows

package main

// Ngoài Windows (chỉ để test): thông báo đã in ra console + ghi log.
func showMessageBox(title, text string) {}
