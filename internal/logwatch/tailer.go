package logwatch

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"time"
)

// TailOptions configures a Client.txt Tailer.
type TailOptions struct {
	PollInterval time.Duration
	FromStart    bool
}

// Tailer continuously tails a PoE 2 Client.txt file and emits parsed Events.
type Tailer struct {
	path string
	opts TailOptions
}

// NewTailer constructs a Tailer for the given Client.txt path.
func NewTailer(path string, opts TailOptions) *Tailer {
	if opts.PollInterval <= 0 {
		opts.PollInterval = 250 * time.Millisecond
	}
	return &Tailer{path: path, opts: opts}
}

// Run tails the file until ctx is cancelled, sending recognized events to out.
func (t *Tailer) Run(ctx context.Context, out chan<- Event) error {
	f, err := os.Open(t.path)
	if err != nil {
		return fmt.Errorf("open log %s: %w", t.path, err)
	}
	defer f.Close()

	var offset int64
	if !t.opts.FromStart {
		offset, err = f.Seek(0, io.SeekEnd)
		if err != nil {
			return fmt.Errorf("seek log end: %w", err)
		}
	}

	reader := bufio.NewReader(f)
	ticker := time.NewTicker(t.opts.PollInterval)
	defer ticker.Stop()

	readPending := func() error {
		for {
			line, err := reader.ReadString('\n')
			if len(line) > 0 {
				offset += int64(len(line))
				if ev, ok := ParseLine(line); ok {
					select {
					case out <- ev:
					case <-ctx.Done():
						return ctx.Err()
					}
				}
			}
			if err != nil {
				if err == io.EOF {
					return nil
				}
				return err
			}
		}
	}

	if err := readPending(); err != nil {
		return err
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			info, err := os.Stat(t.path)
			if err != nil {
				continue
			}
			// Handle log truncation / rotation
			if info.Size() < offset {
				if _, err := f.Seek(0, io.SeekStart); err == nil {
					offset = 0
					reader.Reset(f)
				}
			}
			if err := readPending(); err != nil {
				return err
			}
		}
	}
}
