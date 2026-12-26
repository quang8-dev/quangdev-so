//go:build !windows

package main

import "os"

// Non-Windows builds exist only for tests; shortcuts and the HKCU
// uninstall registry entry are Windows-only.
func shortcutIconLocation(iconPath string) string {
	if iconPath == "" {
		return ""
	}
	return iconPath + ",0"
}
func createShortcut(folder, name, target, workDir, iconPath string) error { return nil }
func removeShortcut(folder, name string)                                  {}
func registerUninstall(dir, iconPath string) error                        { return nil }
func unregisterUninstall()                                                {}
func scheduleSelfDelete(uninstaller, dir string)                          { _ = os.Remove(uninstaller) }
