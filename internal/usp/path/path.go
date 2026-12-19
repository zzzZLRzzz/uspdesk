package path

import (
	"errors"
	"fmt"
	"strings"
)

// Validate performs a syntax check for TR-369 Path Names. It rejects clearly
// malformed paths while remaining permissive for the full search-path grammar.
func Validate(path string) error {
	if path == "" {
		return errors.New("path must not be empty")
	}
	if strings.TrimSpace(path) != path {
		return errors.New("path must not have leading or trailing whitespace")
	}
	if strings.HasPrefix(path, ".") || strings.Contains(path, "..") {
		return errors.New("path must not start with '.' or contain '..'")
	}
	for i := 0; i < len(path); i++ {
		c := path[i]
		if c < 0x20 || c == 0x7f {
			return errors.New("path contains control characters")
		}
		if c == '%' {
			if i+2 >= len(path) || !isHex(path[i+1]) || !isHex(path[i+2]) {
				return errors.New("path must have two hex digits after '%'")
			}
			i += 2
		}
	}
	if err := checkBalanced(path); err != nil {
		return err
	}
	return nil
}

func checkBalanced(path string) error {
	depth := 0
	inQuote := false
	for i := 0; i < len(path); i++ {
		c := path[i]
		switch c {
		case '"':
			if inQuote && i > 0 && path[i-1] == '\\' {
				continue
			}
			if !inQuote {
				inQuote = true
			} else {
				inQuote = false
			}
		case '[':
			if !inQuote {
				depth++
			}
		case ']':
			if !inQuote {
				depth--
				if depth < 0 {
					return errors.New("unmatched ']' in path")
				}
			}
		}
	}
	if inQuote {
		return errors.New("unterminated quote in path")
	}
	if depth != 0 {
		return errors.New("unclosed '[' in path")
	}
	return nil
}

func ValidateObjectPath(path string) error {
	if err := Validate(path); err != nil {
		return err
	}
	if !strings.HasSuffix(path, ".") {
		return fmt.Errorf("object path must end with '.': %q", path)
	}
	return nil
}

func ValidateCommandPath(path string) error {
	if err := Validate(path); err != nil {
		return err
	}
	if !strings.HasSuffix(path, "()") {
		return fmt.Errorf("command path must end with '()': %q", path)
	}
	return nil
}

func ValidateRelativeParam(path string) error {
	if path == "" {
		return errors.New("param name must not be empty")
	}
	if strings.HasPrefix(path, ".") {
		return fmt.Errorf("param name must be a relative path: %q", path)
	}
	if err := Validate(path); err != nil {
		return err
	}
	return nil
}

func isHex(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}
