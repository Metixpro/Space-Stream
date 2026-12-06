package bot

import (
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"movra-stream-bot/internal/config"
)

const (
	// MinCustomDuration allows short durations (e.g. 10s, 30s) for expiry testing while rejecting 0/sub-5s typos.
	MinCustomDuration = 5 * time.Second
	// MaxCustomDuration caps custom durations at 365 days; for permanent links use the true No Expiry option.
	MaxCustomDuration = 365 * 24 * time.Hour
)

var (
	ErrDurationEmpty    = errors.New("duration is empty")
	ErrDurationInvalid  = errors.New("invalid duration format")
	ErrDurationTooShort = errors.New("duration is too short")
	ErrDurationTooLong  = errors.New("duration exceeds maximum allowed")
)

var reDurationPart = regexp.MustCompile(`(?i)(\d+)\s*(s|sec|secs|second|seconds|m|min|mins|minute|minutes|h|hr|hrs|hour|hours|d|day|days|ثانیه|دقیقه|ساعت|روز)`)

// ParseCustomDuration parses and validates a human-friendly custom duration in English or Persian
// (e.g. "30s", "15m", "3h", "1h30m", "2d", "۱ ساعت ۳۰ دقیقه", "۴۵ دقیقه").
// Bare numbers without a unit, zero, negative values, and out-of-range durations are rejected.
func ParseCustomDuration(raw string) (time.Duration, error) {
	s := strings.TrimSpace(config.NormalizeDigits(raw))
	if s == "" {
		return 0, ErrDurationEmpty
	}
	if strings.HasPrefix(s, "-") || strings.HasPrefix(s, "+") {
		return 0, ErrDurationInvalid
	}
	// Strip Persian/English connectors between parts ("و", "and", ",", "+").
	cleaned := strings.NewReplacer(" و ", " ", " and ", " ", ",", " ").Replace(s)
	cleaned = strings.TrimSpace(cleaned)

	matches := reDurationPart.FindAllStringSubmatchIndex(cleaned, -1)
	if len(matches) == 0 {
		return 0, ErrDurationInvalid
	}

	// Ensure no unparsed garbage exists between or outside matched tokens.
	pos := 0
	var totalSeconds int64
	for _, idx := range matches {
		gap := strings.TrimSpace(cleaned[pos:idx[0]])
		if gap != "" {
			return 0, ErrDurationInvalid
		}
		pos = idx[1]

		numStr := cleaned[idx[2]:idx[3]]
		unit := strings.ToLower(strings.TrimSpace(cleaned[idx[4]:idx[5]]))
		val, err := strconv.ParseInt(numStr, 10, 64)
		if err != nil || val <= 0 {
			return 0, ErrDurationInvalid
		}
		var mult int64
		switch unit {
		case "s", "sec", "secs", "second", "seconds", "ثانیه":
			mult = 1
		case "m", "min", "mins", "minute", "minutes", "دقیقه":
			mult = 60
		case "h", "hr", "hrs", "hour", "hours", "ساعت":
			mult = 3600
		case "d", "day", "days", "روز":
			mult = 86400
		default:
			return 0, ErrDurationInvalid
		}
		if val > math.MaxInt64/mult || totalSeconds > math.MaxInt64-val*mult {
			return 0, ErrDurationTooLong
		}
		totalSeconds += val * mult
	}
	if strings.TrimSpace(cleaned[pos:]) != "" {
		return 0, ErrDurationInvalid
	}

	dur := time.Duration(totalSeconds) * time.Second
	if dur < MinCustomDuration {
		return 0, ErrDurationTooShort
	}
	if dur > MaxCustomDuration {
		return 0, ErrDurationTooLong
	}
	return dur, nil
}

var reSizeInput = regexp.MustCompile(`(?i)^(\d+(?:\.\d+)?)\s*(mb|m|mib|gb|g|gib|مگ|مگابایت|گیگ|گیگابایت)?$`)

// parseSizeInput parses human-readable byte sizes such as "512MB", "4GB", "1.5G", "۱۰ گیگ", or "0".
// When a bare positive number has no unit suffix, bareUnit (e.g. GiB for disk, MiB for RAM) is used.
func parseSizeInput(raw string, bareUnit int64) (int64, error) {
	s := strings.TrimSpace(config.NormalizeDigits(raw))
	if s == "" {
		return 0, errors.New("empty size")
	}
	m := reSizeInput.FindStringSubmatch(s)
	if m == nil {
		return 0, errors.New("invalid size")
	}
	val, err := strconv.ParseFloat(m[1], 64)
	if err != nil || math.IsNaN(val) || math.IsInf(val, 0) || val < 0 {
		return 0, errors.New("invalid size number")
	}
	if val == 0 {
		return 0, nil
	}
	unit := strings.ToLower(strings.TrimSpace(m[2]))
	var mult int64
	switch unit {
	case "":
		if bareUnit <= 0 {
			return 0, errors.New("size unit required")
		}
		mult = bareUnit
	case "mb", "m", "mib", "مگ", "مگابایت":
		mult = 1 << 20
	case "gb", "g", "gib", "گیگ", "گیگابایت":
		mult = 1 << 30
	default:
		return 0, errors.New("unsupported size unit")
	}
	if val > float64(math.MaxInt64)/float64(mult) {
		return 0, errors.New("size overflow")
	}
	bytes := int64(math.Round(val * float64(mult)))
	if bytes < 0 {
		return 0, errors.New("size overflow")
	}
	return bytes, nil
}
