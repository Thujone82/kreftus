package main

import (
	"strconv"
	"strings"
	"time"
)

// Kind is one recorded mouse or keyboard action.
type Kind int

const (
	Move Kind = iota
	LeftDown
	LeftUp
	RightDown
	RightUp
	MiddleDown
	MiddleUp
	Wheel
	KeyDown
	KeyUp
)

const (
	maxRecordDuration = 10 * time.Minute
	maxRecordEvents   = 100000
	maxCountdown      = 24 * time.Hour
)

var errDelay = errString("Enter a duration like 5s, 80m, or 1h20m10s, up to 24h.")

type errString string

func (e errString) Error() string { return string(e) }

// RawEvent is a recorded mouse or keyboard sample. Tick is the millisecond
// timestamp since recording started. VK is the virtual-key code for KeyDown
// and KeyUp samples, and Rune is the optional layout/CapsLock-resolved character.
type RawEvent struct {
	Tick  uint32
	Kind  Kind
	X, Y  int32
	Wheel int32
	VK    uint16
	Rune  rune
}

// parseDelay reads a countdown. A bare number is seconds. Otherwise the text
// is a sequence of counts and units, such as 1h20m10s, 80m, or 1200s.
func parseDelay(s string) (time.Duration, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return 0, errDelay
	}
	if digitsOnly(s) {
		return secondsDelay(s)
	}
	var secs uint64
	saw := false
	for i := 0; i < len(s); {
		if s[i] == ' ' || s[i] == '\t' {
			i++
			continue
		}
		j := i
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
		}
		if j == i || j >= len(s) {
			return 0, errDelay
		}
		n, err := strconv.ParseUint(s[i:j], 10, 32)
		if err != nil || n > 100000 {
			return 0, errDelay
		}
		var mult uint64
		switch s[j] {
		case 'h':
			mult = 3600
		case 'm':
			mult = 60
		case 's':
			mult = 1
		default:
			return 0, errDelay
		}
		secs += n * mult
		if secs > uint64(maxCountdown/time.Second) {
			return 0, errDelay
		}
		saw = true
		i = j + 1
	}
	if !saw {
		return 0, errDelay
	}
	return time.Duration(secs) * time.Second, nil
}

func digitsOnly(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func secondsDelay(s string) (time.Duration, error) {
	n, err := strconv.ParseUint(s, 10, 32)
	if err != nil || n > uint64(maxCountdown/time.Second) {
		return 0, errDelay
	}
	return time.Duration(n) * time.Second, nil
}

// overRecordLimit reports whether a recording has hit the time or event cap.
func overRecordLimit(elapsed time.Duration, events int) bool {
	return elapsed >= maxRecordDuration || events >= maxRecordEvents
}

// lerpCoord is the point `elapsed` of the way from `from` to `to` over `span`.
func lerpCoord(from, to int32, elapsed, span time.Duration) int32 {
	if span <= 0 || elapsed >= span {
		return to
	}
	if elapsed <= 0 {
		return from
	}
	return from + int32(int64(to-from)*int64(elapsed)/int64(span))
}
