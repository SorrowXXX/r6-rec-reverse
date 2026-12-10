//go:build !windows

package main

import "io"

// waitIfOwnWindow only matters on Windows, see wait_windows.go.
func waitIfOwnWindow(io.Writer) {}
