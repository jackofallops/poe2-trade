package logwatch

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// EventKind categorizes parsed Client.txt lines.
type EventKind string

const (
	EventTradeWhisperIn  EventKind = "trade_whisper_in"
	EventTradeWhisperOut EventKind = "trade_whisper_out"
	EventWhisperIn       EventKind = "whisper_in"
	EventWhisperOut      EventKind = "whisper_out"
	EventAreaEntered     EventKind = "area_entered"
	EventPlayerJoined    EventKind = "player_joined"
	EventPlayerLeft      EventKind = "player_left"
)

// Event represents a structured game event parsed from PoE 2's Client.txt.
type Event struct {
	Timestamp time.Time `json:"timestamp"`
	Kind      EventKind `json:"kind"`
	Player    string    `json:"player,omitempty"`
	Guild     string    `json:"guild,omitempty"`
	Message   string    `json:"message,omitempty"`
	Area      string    `json:"area,omitempty"`
	Trade     *TradeOffer `json:"trade,omitempty"`
	RawLine   string    `json:"raw_line"`
}

// TradeOffer holds structured details extracted from a standard PoE 2 trade whisper.
type TradeOffer struct {
	ItemName string  `json:"item_name"`
	Price    float64 `json:"price"`
	Currency string  `json:"currency"`
	League   string  `json:"league"`
	StashTab string  `json:"stash_tab,omitempty"`
	Left     int     `json:"left,omitempty"`
	Top      int     `json:"top,omitempty"`
}

var (
	// Standard PoE Client.txt prefix:
	// 2026/12/29 15:40:12 12345678 abc [INFO Client 1234] : <payload>
	reLogLine = regexp.MustCompile(`^(\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2})\s+\d+\s+\S+\s+\[INFO Client \d+\]\s*:\s*(.+)$`)

	// Whisper payload: @From <Guild> PlayerName: message  OR  @To PlayerName: message
	reWhisper = regexp.MustCompile(`^@(From|To)\s+(?:<([^>]+)>\s+)?([^:]+):\s*(.+)$`)

	// English PoE 2 trade whisper:
	// Hi, I would like to buy your Viper Coil Sapphire Ring listed for 40 exalted in Conquerors of Wraeclast (stash tab "Sell"; position: left 3, top 7)
	reTradeWhisper = regexp.MustCompile(`^Hi, I would like to buy your (.+?) listed for (\d+(?:\.\d+)?) (.+?) in (.+?)(?: \(stash tab "([^"]+)"; position: left (\d+), top (\d+)\))?$`)

	reAreaEntered  = regexp.MustCompile(`^You have entered (.+?)\.$`)
	rePlayerJoined = regexp.MustCompile(`^(.+?) has joined the area\.$`)
	rePlayerLeft   = regexp.MustCompile(`^(.+?) has left the area\.$`)
)

// ParseLine parses a single Client.txt line into an Event.
// Returns (event, true) if the line is a recognized trade/session event, or (zero, false) otherwise.
func ParseLine(line string) (Event, bool) {
	line = strings.TrimRight(line, "\r\n")
	m := reLogLine.FindStringSubmatch(line)
	if len(m) != 3 {
		return Event{}, false
	}

	ts, _ := time.ParseInLocation("2006/01/02 15:04:05", m[1], time.Local)
	payload := strings.TrimSpace(m[2])

	if wm := reWhisper.FindStringSubmatch(payload); len(wm) == 5 {
		dir, guild, player, msg := wm[1], wm[2], strings.TrimSpace(wm[3]), strings.TrimSpace(wm[4])
		ev := Event{
			Timestamp: ts,
			Player:    player,
			Guild:     guild,
			Message:   msg,
			RawLine:   line,
		}
		if tm := reTradeWhisper.FindStringSubmatch(msg); len(tm) == 8 {
			price, _ := strconv.ParseFloat(tm[2], 64)
			left, _ := strconv.Atoi(tm[6])
			top, _ := strconv.Atoi(tm[7])
			ev.Trade = &TradeOffer{
				ItemName: tm[1],
				Price:    price,
				Currency: strings.TrimSpace(tm[3]),
				League:   strings.TrimSpace(tm[4]),
				StashTab: tm[5],
				Left:     left,
				Top:      top,
			}
			if dir == "From" {
				ev.Kind = EventTradeWhisperIn
			} else {
				ev.Kind = EventTradeWhisperOut
			}
			return ev, true
		}

		if dir == "From" {
			ev.Kind = EventWhisperIn
		} else {
			ev.Kind = EventWhisperOut
		}
		return ev, true
	}

	if am := reAreaEntered.FindStringSubmatch(payload); len(am) == 2 {
		return Event{
			Timestamp: ts,
			Kind:      EventAreaEntered,
			Area:      am[1],
			RawLine:   line,
		}, true
	}

	if jm := rePlayerJoined.FindStringSubmatch(payload); len(jm) == 2 {
		return Event{
			Timestamp: ts,
			Kind:      EventPlayerJoined,
			Player:    jm[1],
			RawLine:   line,
		}, true
	}

	if lm := rePlayerLeft.FindStringSubmatch(payload); len(lm) == 2 {
		return Event{
			Timestamp: ts,
			Kind:      EventPlayerLeft,
			Player:    lm[1],
			RawLine:   line,
		}, true
	}

	return Event{}, false
}
