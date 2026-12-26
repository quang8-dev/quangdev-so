//go:build !windows

package main

import "os"

// Non-Windows builds exist only for tests; shortcuts (internal/shortcut)
// and the HKCU uninstall registry entry are Windows-only.
func registerUninstall(dir, iconPath string) error { return nil }
func unregisterUninstall()                         {}
func scheduleSelfDelete(uninstaller, dir string)   { _ = os.Remove(uninstaller) }
