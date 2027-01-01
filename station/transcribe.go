package station

import (
	anf "anandfactory/sdk"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"
)

type TranscribeResult struct {
	Text     string  `json:"text"`
	Language string  `json:"language,omitempty"`
	Duration float64 `json:"duration,omitempty"`
}

type TranscribeRawOptions struct {
	Codec      string
	SampleRate int
	Channels   int
}

func Transcribe(ctx context.Context, audioPath string) (*TranscribeResult, error) {
	c := Platform()
	if c == nil {
		return nil, fmt.Errorf("platform client not available")
	}

	provider := ANFSTTProvider
	if provider == "" {
		return nil, fmt.Errorf("STT provider not configured")
	}
	programID := ANFProgramID
	if programID == "" {
		return nil, fmt.Errorf("program ID not configured")
	}

	var opts *anf.TranscribeOptions
	if ANFStationUUID != "" {
		opts = &anf.TranscribeOptions{StationID: ANFStationUUID}
	}

	result, err := c.Transcribe(ctx, provider, programID, audioPath, opts)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, nil
	}
	return &TranscribeResult{
		Text:     result.Text,
		Language: result.Language,
		Duration: result.Duration,
	}, nil
}

func TranscribeRaw(ctx context.Context, frames [][]byte, opts *TranscribeRawOptions) (*TranscribeResult, error) {
	c := Platform()
	if c == nil {
		return nil, fmt.Errorf("platform client not available")
	}

	provider := ANFSTTProvider
	if provider == "" {
		return nil, fmt.Errorf("STT provider not configured")
	}
	programID := ANFProgramID
	if programID == "" {
		return nil, fmt.Errorf("program ID not configured")
	}

	anfOpts := &anf.TranscribeRawOptions{}
	if opts != nil {
		anfOpts.Codec = opts.Codec
		anfOpts.SampleRate = opts.SampleRate
		anfOpts.Channels = opts.Channels
	}
	if ANFStationUUID != "" {
		anfOpts.StationID = ANFStationUUID
	}

	result, err := c.TranscribeRaw(ctx, provider, programID, frames, anfOpts)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, nil
	}
	return &TranscribeResult{
		Text:     result.Text,
		Language: result.Language,
		Duration: result.Duration,
	}, nil
}

func CmdTranscribe(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: transcribe <audio_file>")
	}
	audioPath := args[0]

	if _, err := os.Stat(audioPath); err != nil {
		return fmt.Errorf("audio file not found: %s", audioPath)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	result, err := Transcribe(ctx, audioPath)
	if err != nil {
		return fmt.Errorf("transcription failed: %w", err)
	}

	out, _ := json.Marshal(result)
	fmt.Println(string(out))
	return nil
}
