package station

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"time"
)

type LogCapture struct {
	buf     bytes.Buffer
	mu      sync.Mutex
	origOut *os.File
	origErr *os.File
	pipeOut *os.File
	pipeErr *os.File
	readOut *os.File
	readErr *os.File
	done    chan struct{}
	lineBuf []byte
}

var activeLogCapture *LogCapture

func StartLogCapture() {
	lc := &LogCapture{
		origOut: os.Stdout,
		origErr: os.Stderr,
		done:    make(chan struct{}),
	}

	outR, outW, err := os.Pipe()
	if err != nil {
		return
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		outR.Close()
		outW.Close()
		return
	}

	lc.pipeOut = outW
	lc.pipeErr = errW
	lc.readOut = outR
	lc.readErr = errR

	os.Stdout = outW
	os.Stderr = errW

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		lc.tee(outR, lc.origOut, true)
	}()
	go func() {
		defer wg.Done()
		lc.tee(errR, lc.origErr, false)
	}()
	go func() {
		wg.Wait()
		close(lc.done)
	}()

	activeLogCapture = lc
}

type jsonlEntry struct {
	Time  string `json:"time"`
	Level string `json:"level"`
	Msg   string `json:"msg"`
}

func (lc *LogCapture) tee(r, orig *os.File, captureToJSONL bool) {
	buf := make([]byte, 4096)
	var lineBuf []byte
	for {
		n, err := r.Read(buf)
		if n > 0 {
			orig.Write(buf[:n])
			lc.mu.Lock()
			lc.buf.Write(buf[:n])
			lc.mu.Unlock()

			if captureToJSONL {
				lineBuf = append(lineBuf, buf[:n]...)
				for {
					idx := bytes.IndexByte(lineBuf, '\n')
					if idx < 0 {
						break
					}
					line := strings.TrimRight(string(lineBuf[:idx]), "\r")
					lineBuf = lineBuf[idx+1:]
					if line == "" {
						continue
					}
					lc.writeJSONLLine(line)
				}
			}
		}
		if err != nil {
			if captureToJSONL && len(lineBuf) > 0 {
				line := strings.TrimRight(string(lineBuf), "\r\n")
				if line != "" {
					lc.writeJSONLLine(line)
				}
			}
			break
		}
	}
}

func (lc *LogCapture) writeJSONLLine(line string) {
	loggerMu.Lock()
	f := activeLogFile
	loggerMu.Unlock()
	if f == nil {
		return
	}
	entry := jsonlEntry{
		Time:  time.Now().Format(time.RFC3339Nano),
		Level: "INFO",
		Msg:   stripANSI(line),
	}
	data, err := json.Marshal(entry)
	if err != nil {
		return
	}
	data = append(data, '\n')
	loggerMu.Lock()
	if activeLogFile != nil {
		activeLogFile.Write(data)
	}
	loggerMu.Unlock()
}

func StopLogCapture() []byte {
	lc := activeLogCapture
	if lc == nil {
		return nil
	}
	activeLogCapture = nil

	os.Stdout = lc.origOut
	os.Stderr = lc.origErr
	lc.pipeOut.Close()
	lc.pipeErr.Close()
	// Subprocesses (BLE bridge, etc.) may hold inherited pipe fds —
	// close read ends after a grace period to unblock tee goroutines.
	select {
	case <-lc.done:
	case <-time.After(2 * time.Second):
		lc.readOut.Close()
		lc.readErr.Close()
		select {
		case <-lc.done:
		case <-time.After(3 * time.Second):
		}
	}

	lc.mu.Lock()
	defer lc.mu.Unlock()
	data := make([]byte, lc.buf.Len())
	copy(data, lc.buf.Bytes())
	return data
}

func GetCapturedLog() []byte {
	lc := activeLogCapture
	if lc == nil {
		return nil
	}
	lc.mu.Lock()
	defer lc.mu.Unlock()
	data := make([]byte, lc.buf.Len())
	copy(data, lc.buf.Bytes())
	return data
}
