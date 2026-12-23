package guide

import "time"

// parseTime reads XMLTV's "20260102150405 +0100". Seconds and zone are
// optional; no zone means UTC.
func parseTime(b []byte) (int64, bool) {
	digits := 0
	for digits < len(b) && b[digits] >= '0' && b[digits] <= '9' {
		digits++
	}
	if digits != 12 && digits != 14 {
		return 0, false
	}
	num := func(from, n int) int { return number(b[from : from+n]) }
	year, month, day := num(0, 4), num(4, 2), num(6, 2)
	hour, minute, second := num(8, 2), num(10, 2), 0
	if digits == 14 {
		second = num(12, 2)
	}
	if year < 1970 || year > 2200 || month < 1 || month > 12 || day < 1 || day > 31 || hour > 24 || minute > 59 || second > 60 {
		return 0, false
	}
	offset, ok := parseZone(b[digits:])
	if !ok {
		return 0, false
	}
	return time.Date(year, time.Month(month), day, hour, minute, second, 0, time.UTC).Unix() - offset, true
}

// parseZone reads " +0100", "-05:30", "Z", "UTC", "GMT" or nothing.
func parseZone(b []byte) (int64, bool) {
	for len(b) > 0 && b[0] == ' ' {
		b = b[1:]
	}
	switch string(b) {
	case "", "Z", "UTC", "GMT":
		return 0, true
	}
	if len(b) == 6 && b[3] == ':' {
		b = []byte{b[0], b[1], b[2], b[4], b[5]}
	}
	if len(b) != 5 || (b[0] != '+' && b[0] != '-') {
		return 0, false
	}
	for _, c := range b[1:] {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	hours := int64(b[1]-'0')*10 + int64(b[2]-'0')
	minutes := int64(b[3]-'0')*10 + int64(b[4]-'0')
	if hours > 18 || minutes > 59 {
		return 0, false
	}
	off := hours*3600 + minutes*60
	if b[0] == '-' {
		off = -off
	}
	return off, true
}

// number reads digits; -1 when there is anything else.
func number(b []byte) int {
	v := 0
	for _, c := range b {
		if c < '0' || c > '9' {
			return -1
		}
		v = v*10 + int(c-'0')
	}
	return v
}

// parseDay reads the day of "20260102" or of a whole time, as days since 1970.
func parseDay(b []byte) (int32, bool) {
	if len(b) == 10 && b[4] == '-' && b[7] == '-' { // 2026-01-02
		b = []byte{b[0], b[1], b[2], b[3], b[5], b[6], b[8], b[9]}
	}
	if len(b) < 8 {
		return 0, false
	}
	year, month, day := number(b[:4]), number(b[4:6]), number(b[6:8])
	if year < 1970 || year > 2200 || month < 1 || month > 12 || day < 1 || day > 31 {
		return 0, false
	}
	return int32(time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC).Unix() / 86400), true
}
