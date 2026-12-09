package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"regexp"
	"strings"
	"testing"
)

var cell = regexp.MustCompile("\x1b\\[(\\d+);(\\d+)m▀")

// parseQR is the inverse of renderQR: it rebuilds the module matrix from the
// escape sequences, so the test proves the terminal output loses nothing.
func parseQR(out string) [][]bool {
	var m [][]bool
	for _, line := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		var top, bottom []bool
		for _, c := range cell.FindAllStringSubmatch(line, -1) {
			top = append(top, c[1] == "30")
			bottom = append(bottom, c[2] == "40")
		}
		m = append(m, top, bottom)
	}
	return m
}

func TestRenderQRRoundTrip(t *testing.T) {
	for _, text := range []string{
		"https://192.168.31.191:789/",
		"http://10.0.0.2:788/",
		"http://192.168.100.200:8080/",
	} {
		want, err := qrMatrix(text)
		if err != nil {
			t.Fatal(err)
		}
		out, err := renderQR(text, "    ")
		if err != nil {
			t.Fatal(err)
		}
		got := parseQR(out)
		for y := range want {
			for x := range want[y] {
				if got[y][x] != want[y][x] {
					t.Fatalf("%q: module (%d,%d) differs after rendering", text, x, y)
				}
			}
		}
		// A padding row may be added when the size is odd; it must be blank.
		for y := len(want); y < len(got); y++ {
			for _, dark := range got[y] {
				if dark {
					t.Fatalf("%q: padding row %d is not blank", text, y)
				}
			}
		}
		if lines := strings.Count(out, "\n"); lines != (len(want)+1)/2 {
			t.Fatalf("%q: %d lines for %d module rows", text, lines, len(want))
		}
	}
}

// With VRIME_QR_PNG=<file> the matrix parsed back from the terminal output is
// written as an image, so a real QR decoder can check the whole chain.
func TestWriteQRImage(t *testing.T) {
	path := os.Getenv("VRIME_QR_PNG")
	if path == "" {
		t.Skip("set VRIME_QR_PNG to write an image")
	}
	out, err := renderQR("https://192.168.31.191:789/", "")
	if err != nil {
		t.Fatal(err)
	}
	m := parseQR(out)
	const scale = 12
	img := image.NewGray(image.Rect(0, 0, len(m[0])*scale, len(m)*scale))
	for y := range m {
		for x := range m[y] {
			c := color.Gray{Y: 255}
			if m[y][x] {
				c = color.Gray{Y: 0}
			}
			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					img.SetGray(x*scale+dx, y*scale+dy, c)
				}
			}
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
