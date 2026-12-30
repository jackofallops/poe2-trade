package overlay

import (
	"context"
	"strings"
	"sync"

	"golang.design/x/clipboard"
)

// ClipboardWatcher monitors the OS clipboard for PoE 2 Ctrl+C item dumps.
type ClipboardWatcher struct {
	mu       sync.Mutex
	ready    bool
	suppress string
}

// NewClipboardWatcher initializes the cross-platform OS clipboard.
func NewClipboardWatcher() (*ClipboardWatcher, error) {
	if err := clipboard.Init(); err != nil {
		return &ClipboardWatcher{ready: false}, err
	}
	return &ClipboardWatcher{ready: true}, nil
}

// Write copies plain text to the system clipboard without re-triggering the watcher.
func (w *ClipboardWatcher) Write(text string) {
	if !w.ready {
		return
	}
	w.mu.Lock()
	w.suppress = strings.TrimSpace(text)
	w.mu.Unlock()
	_, _ = clipboard.Write(context.Background(), clipboard.FmtText, []byte(text))
}

// Read returns the current plain-text clipboard content.
func (w *ClipboardWatcher) Read() string {
	if !w.ready {
		return ""
	}
	b, err := clipboard.Read(context.Background(), clipboard.FmtText)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// Watch streams PoE 2 item clipboard strings to onItem until ctx is cancelled.
func (w *ClipboardWatcher) Watch(ctx context.Context, onItem func(raw string)) {
	if !w.ready {
		return
	}
	ch := clipboard.Watch(ctx, clipboard.FmtText)
	for {
		select {
		case <-ctx.Done():
			return
		case data, ok := <-ch:
			if !ok {
				return
			}
			if data.Sensitive {
				continue
			}
			text := strings.TrimSpace(string(data.Bytes))
			if text == "" {
				continue
			}
			w.mu.Lock()
			suppressed := w.suppress != "" && text == w.suppress
			if suppressed {
				w.suppress = ""
			}
			w.mu.Unlock()
			if suppressed {
				continue
			}
			if looksLikePoE2Item(text) {
				onItem(text)
			}
		}
	}
}

func looksLikePoE2Item(s string) bool {
	return strings.Contains(s, "Rarity:") && (strings.Contains(s, "Item Class:") || strings.Contains(s, "--------"))
}
