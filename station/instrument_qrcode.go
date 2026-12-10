package station

import (
	"context"
	"fmt"
	"strings"

	qrcode "github.com/skip2/go-qrcode"
)

type TerminalQRCode struct {
	open bool
}

func NewTerminalQRCode() *TerminalQRCode {
	return &TerminalQRCode{}
}

func (t *TerminalQRCode) Name() string                 { return "terminal-qrcode" }
func (t *TerminalQRCode) IsOpen() bool                 { return t.open }
func (t *TerminalQRCode) Open(_ context.Context) error { t.open = true; return nil }
func (t *TerminalQRCode) Close() error                 { t.open = false; return nil }
func (t *TerminalQRCode) Backend() string              { return "terminal" }
func (t *TerminalQRCode) Address() string              { return "stdout" }

func (t *TerminalQRCode) Print(data string) error {
	out := TerminalOut()

	fmt.Fprintln(out)
	fmt.Fprintln(out, strings.Repeat("─", 50))

	printQR(data)

	fmt.Fprintf(out, "  %s\n", data)
	fmt.Fprintln(out, strings.Repeat("─", 50))
	fmt.Fprintln(out)

	return nil
}

func printQR(data string) {
	out := TerminalOut()
	qr, err := qrcode.New(data, qrcode.Medium)
	if err != nil {
		fmt.Fprintf(out, "  QR error: %v\n", err)
		return
	}
	qr.DisableBorder = false
	bitmap := qr.Bitmap()

	for y := 0; y < len(bitmap)-1; y += 2 {
		fmt.Fprint(out, "  ")
		for x := 0; x < len(bitmap[y]); x++ {
			top := bitmap[y][x]
			bot := bitmap[y+1][x]
			switch {
			case top && bot:
				fmt.Fprint(out, "█")
			case top && !bot:
				fmt.Fprint(out, "▀")
			case !top && bot:
				fmt.Fprint(out, "▄")
			default:
				fmt.Fprint(out, " ")
			}
		}
		fmt.Fprintln(out)
	}
	if len(bitmap)%2 == 1 {
		fmt.Fprint(out, "  ")
		for x := 0; x < len(bitmap[len(bitmap)-1]); x++ {
			if bitmap[len(bitmap)-1][x] {
				fmt.Fprint(out, "▀")
			} else {
				fmt.Fprint(out, " ")
			}
		}
		fmt.Fprintln(out)
	}
}
