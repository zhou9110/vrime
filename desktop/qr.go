package main

import (
	"fmt"
	"strings"

	"rsc.io/qr"
)

// quietZone is the blank border around the code, in modules. The QR standard
// asks for 4; phone cameras are fine with 2 and it keeps the terminal output small.
const quietZone = 2

// qrMatrix encodes text as a QR code, including the quiet zone.
// true means a dark module.
func qrMatrix(text string) ([][]bool, error) {
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return nil, err
	}
	n := code.Size + 2*quietZone
	m := make([][]bool, n)
	for y := range m {
		m[y] = make([]bool, n)
		for x := range m[y] {
			cx, cy := x-quietZone, y-quietZone
			if cx >= 0 && cy >= 0 && cx < code.Size && cy < code.Size {
				m[y][x] = code.Black(cx, cy)
			}
		}
	}
	return m, nil
}

// renderQR draws a QR code for the terminal, two module rows per text line
// using the upper-half block. Colours are set explicitly (black on white, as
// scanners expect) so it looks the same in dark and light terminals.
func renderQR(text, indent string) (string, error) {
	m, err := qrMatrix(text)
	if err != nil {
		return "", err
	}
	const (
		black = 30 // foreground
		white = 97
	)
	var b strings.Builder
	for y := 0; y < len(m); y += 2 {
		b.WriteString(indent)
		for x := range m[y] {
			top := m[y][x]
			bottom := y+1 < len(m) && m[y+1][x]
			fg, bg := white, black+10
			if top {
				fg = black
			}
			if !bottom {
				bg = white + 10
			}
			fmt.Fprintf(&b, "\x1b[%d;%dm▀", fg, bg)
		}
		b.WriteString("\x1b[0m\n")
	}
	return b.String(), nil
}
