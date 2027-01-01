package overlay

import (
	"context"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"golang.design/x/clipboard"
)

// ClipboardWatcher monitors the OS clipboard for PoE 2 Ctrl+C item dumps.
type ClipboardWatcher struct {
	mu          sync.Mutex
	ready       bool
	suppress    string
	suppressAll bool
}

// SetSuppressAll temporarily pauses watcher callbacks (e.g. while Cmd+E/Alt+E probes the clipboard).
func (w *ClipboardWatcher) SetSuppressAll(suppress bool) {
	w.mu.Lock()
	w.suppressAll = suppress
	w.mu.Unlock()
}

// SuppressNext ignores the next watcher delivery matching text (used when Cmd+E already handled it).
func (w *ClipboardWatcher) SuppressNext(text string) {
	w.mu.Lock()
	w.suppress = strings.TrimSpace(text)
	w.mu.Unlock()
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
// If changeCountFn is non-nil (e.g. macOS NSPasteboard.changeCount), it polls at 120ms
// instead of golang.design/x/clipboard's default 1s macOS ticker for snappy Quick-Quote updates.
func (w *ClipboardWatcher) Watch(ctx context.Context, changeCountFn func() int64, onItem func(raw string)) {
	if !w.ready {
		return
	}
	handleText := func(text string) {
		text = strings.TrimSpace(text)
		if text == "" {
			return
		}
		w.mu.Lock()
		suppressed := w.suppressAll || (w.suppress != "" && text == w.suppress)
		if !w.suppressAll && suppressed {
			w.suppress = ""
		}
		w.mu.Unlock()
		isItem := looksLikePoE2Item(text)
		if os.Getenv("POE2_DEBUG") == "1" {
			firstLine, _, _ := strings.Cut(text, "\n")
			log.Printf("[DEBUG] clipboard changed: len=%d suppressed=%v isPoE2=%v first=%q", len(text), suppressed, isItem, firstLine)
		}
		if suppressed {
			return
		}
		if isItem {
			onItem(text)
		}
	}

	if changeCountFn != nil {
		last := changeCountFn()
		ticker := time.NewTicker(120 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				cur := changeCountFn()
				if cur == last {
					continue
				}
				last = cur
				if text := w.Read(); text != "" {
					handleText(text)
				}
			}
		}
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
			handleText(string(data.Bytes))
		}
	}
}

func looksLikePoE2Item(s string) bool {
	return strings.Contains(s, "Rarity:") && (strings.Contains(s, "Item Class:") || strings.Contains(s, "--------"))
}
