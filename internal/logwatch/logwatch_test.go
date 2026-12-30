package logwatch

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseClientLogLines(t *testing.T) {
	inLine := `2026/12/29 15:40:12 12345678 abc [INFO Client 1234] : @From <GILD> BuyerName: Hi, I would like to buy your Viper Coil Sapphire Ring listed for 40 exalted in Conquerors of Wraeclast (stash tab "Sell"; position: left 3, top 7)`
	ev, ok := ParseLine(inLine)
	if !ok {
		t.Fatalf("expected trade whisper to parse")
	}
	if ev.Kind != EventTradeWhisperIn || ev.Player != "BuyerName" || ev.Guild != "GILD" {
		t.Errorf("unexpected whisper meta: %+v", ev)
	}
	if ev.Trade == nil || ev.Trade.ItemName != "Viper Coil Sapphire Ring" || ev.Trade.Price != 40 || ev.Trade.Currency != "exalted" || ev.Trade.StashTab != "Sell" || ev.Trade.Left != 3 || ev.Trade.Top != 7 {
		t.Errorf("unexpected trade offer: %+v", ev.Trade)
	}

	areaLine := `2026/12/29 15:41:00 12345678 abc [INFO Client 1234] : You have entered Ziggurat Refuge.`
	ev2, ok := ParseLine(areaLine)
	if !ok || ev2.Kind != EventAreaEntered || ev2.Area != "Ziggurat Refuge" {
		t.Errorf("unexpected area event: %+v (ok=%v)", ev2, ok)
	}
}

func TestTailerEmitsAppendedEvents(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "Client.txt")
	if err := os.WriteFile(logPath, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	events := make(chan Event, 4)
	tailer := NewTailer(logPath, TailOptions{PollInterval: 20 * time.Millisecond})

	go func() {
		_ = tailer.Run(ctx, events)
	}()

	time.Sleep(40 * time.Millisecond)

	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("2026/12/29 15:45:00 12345678 abc [INFO Client 1234] : You have entered The Ziggurat Encampment.\n")
	_ = f.Close()

	select {
	case ev := <-events:
		if ev.Kind != EventAreaEntered || ev.Area != "The Ziggurat Encampment" {
			t.Fatalf("unexpected event: %+v", ev)
		}
	case <-ctx.Done():
		t.Fatalf("timed out waiting for tailer event")
	}
}
