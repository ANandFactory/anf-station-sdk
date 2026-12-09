package station

import (
	"context"
	"fmt"
	"strings"

	qrcode "github.com/skip2/go-qrcode"
)

type TerminalBarcode struct {
	open bool
}

func NewTerminalBarcode() *TerminalBarcode {
	return &TerminalBarcode{}
}

func (t *TerminalBarcode) Name() string                 { return "terminal-barcode" }
func (t *TerminalBarcode) IsOpen() bool                 { return t.open }
func (t *TerminalBarcode) Open(_ context.Context) error { t.open = true; return nil }
func (t *TerminalBarcode) Close() error                 { t.open = false; return nil }
func (t *TerminalBarcode) Backend() string              { return "terminal" }
func (t *TerminalBarcode) Address() string              { return "stdout" }

func (t *TerminalBarcode) Print(data string) error {
	return t.PrintWithLabel(data, "")
}

func (t *TerminalBarcode) PrintWithLabel(data, label string) error {
	qr, err := qrcode.New(data, qrcode.Medium)
	if err != nil {
		return fmt.Errorf("generate QR: %w", err)
	}
	qr.DisableBorder = false
	bitmap := qr.Bitmap()

	fmt.Println()
	fmt.Println(strings.Repeat("─", 40))
	for y := 0; y < len(bitmap)-1; y += 2 {
		fmt.Print("  ")
		for x := 0; x < len(bitmap[y]); x++ {
			top := bitmap[y][x]
			bot := bitmap[y+1][x]
			switch {
			case top && bot:
				fmt.Print("█")
			case top && !bot:
				fmt.Print("▀")
			case !top && bot:
				fmt.Print("▄")
			default:
				fmt.Print(" ")
			}
		}
		fmt.Println()
	}
	if len(bitmap)%2 == 1 {
		fmt.Print("  ")
		for x := 0; x < len(bitmap[len(bitmap)-1]); x++ {
			if bitmap[len(bitmap)-1][x] {
				fmt.Print("▀")
			} else {
				fmt.Print(" ")
			}
		}
		fmt.Println()
	}

	if label != "" {
		fmt.Printf("  %s\n", label)
	}
	fmt.Printf("  %s\n", data)
	fmt.Println(strings.Repeat("─", 40))
	fmt.Println()

	return nil
}
