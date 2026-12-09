package main

import (
	"syscall"
	"unsafe"
)

// setupConsole prepares the Windows console for UTF-8 text (Chinese) and ANSI
// colours (the QR code). It reports whether colours are available; very old
// consoles do not support them.
func setupConsole() bool {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	const cpUTF8 = 65001
	_, _, _ = kernel32.NewProc("SetConsoleOutputCP").Call(cpUTF8)

	handle, err := syscall.GetStdHandle(syscall.STD_OUTPUT_HANDLE)
	if err != nil {
		return false
	}
	var mode uint32
	if r, _, _ := kernel32.NewProc("GetConsoleMode").Call(uintptr(handle), uintptr(unsafe.Pointer(&mode))); r == 0 {
		return false
	}
	const enableVirtualTerminalProcessing = 0x0004
	r, _, _ := kernel32.NewProc("SetConsoleMode").Call(uintptr(handle), uintptr(mode|enableVirtualTerminalProcessing))
	return r != 0
}
