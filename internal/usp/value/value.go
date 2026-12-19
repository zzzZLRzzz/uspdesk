package value

import (
	"fmt"
	"strconv"
	"strings"
)

// TR-106 Appendix I.4 string representations, minimal helpers used by Mock Agent and UI hints.

func ParseBool(s string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "1":
		return true, nil
	case "false", "0":
		return false, nil
	default:
		return false, fmt.Errorf("invalid boolean value %q", s)
	}
}

func FormatBool(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func ParseInt(s string) (int64, error) {
	v, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid int value %q", s)
	}
	return v, nil
}

func ParseUint(s string) (uint64, error) {
	v, err := strconv.ParseUint(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid unsignedInt value %q", s)
	}
	return v, nil
}
