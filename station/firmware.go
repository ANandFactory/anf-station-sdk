package station

import (
	"crypto/sha256"
	"fmt"
)

var (
	appHex         []byte
	netHex         []byte
	currentProgram ProgramConfig
)

func Init(prog ProgramConfig, app, net []byte) {
	currentProgram = prog
	appHex = app
	netHex = net
}

func SetFirmware(app, net []byte) {
	appHex = app
	netHex = net
}

func SetFirmwareWithHashes(app, net []byte) {
	SetFirmware(app, net)
	if AppHash == "" && len(app) > 0 {
		AppHash = fmt.Sprintf("%x", sha256.Sum256(app))
	}
	if NetHash == "" && len(net) > 0 {
		NetHash = fmt.Sprintf("%x", sha256.Sum256(net))
	}
}

// ActiveProgram returns the program identity set by RunSingle at startup.
func ActiveProgram() ProgramConfig {
	return currentProgram
}

func AppHex() []byte { return appHex }
func NetHex() []byte { return netHex }
