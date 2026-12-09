//go:build !windows

package main

// setupConsole prepares the terminal for UTF-8 text and ANSI colours.
// Unix terminals already handle both.
func setupConsole() bool { return true }
