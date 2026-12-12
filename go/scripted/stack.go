package main

import (
	"strconv"
	"strings"
	"time"
)

func parseHHMM(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	parts := strings.Split(s, ":")
	if len(parts) != 2 {
		return 0, false
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

func isWithinScheduleWindow(startHHMM, endHHMM string, now time.Time) bool {
	sTrim := strings.TrimSpace(startHHMM)
	eTrim := strings.TrimSpace(endHHMM)
	if sTrim == "" && eTrim == "" {
		return true
	}
	startMin, okStart := parseHHMM(sTrim)
	endMin, okEnd := parseHHMM(eTrim)
	if !okStart || !okEnd {
		return true
	}
	curMin := now.Hour()*60 + now.Minute()
	if startMin == endMin {
		return true
	}
	if startMin < endMin {
		return curMin >= startMin && curMin < endMin
	}
	// Overnight window (e.g. 22:00 to 06:00)
	return curMin >= startMin || curMin < endMin
}

func selectSmartCardIndex(items []StackItem, relevances map[string]float64, currentIndex int, now time.Time) int {
	if len(items) == 0 {
		return 0
	}
	if currentIndex < 0 || currentIndex >= len(items) {
		currentIndex = 0
	}

	bestRel := 0.0
	bestRelIdx := -1
	for offset := 0; offset < len(items); offset++ {
		idx := (currentIndex + offset) % len(items)
		score := relevances[items[idx].ID]
		if score > bestRel {
			bestRel = score
			bestRelIdx = idx
		}
	}
	if bestRelIdx >= 0 {
		return bestRelIdx
	}

	var matching []int
	for i, it := range items {
		if isWithinScheduleWindow(it.ScheduleStart, it.ScheduleEnd, now) {
			matching = append(matching, i)
		}
	}
	if len(matching) == 0 {
		return (currentIndex + 1) % len(items)
	}
	for _, idx := range matching {
		if idx > currentIndex {
			return idx
		}
	}
	return matching[0]
}
