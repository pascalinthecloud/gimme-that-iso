// Package ui prints the parts of the output meant for people.
package ui

import (
	_ "embed"
	"fmt"
	"io"
)

//go:embed banner.txt
var banner string

// PrintBanner writes the startup banner.
func PrintBanner(w io.Writer) {
	_, _ = fmt.Fprintln(w, banner)
}
