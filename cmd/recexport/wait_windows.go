//go:build windows

package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"syscall"
	"unsafe"
)

// waitIfOwnWindow keeps the console window open when Windows opened it for this
// program alone (double click, or a folder dropped on the .exe), so that the
// user can read the result. In a terminal it does nothing.
func waitIfOwnWindow(w io.Writer) {
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("GetConsoleProcessList")
	if proc.Find() != nil {
		return
	}
	var ids [2]uint32
	n, _, _ := proc.Call(uintptr(unsafe.Pointer(&ids[0])), uintptr(len(ids)))
	if n != 1 {
		return
	}
	fmt.Fprintln(w, "\nPress Enter to close this window.")
	bufio.NewReader(os.Stdin).ReadString('\n')
}
