package endpointid

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type File struct {
	EndpointID string `json:"endpoint_id"`
}

func Path(dataDir string) string {
	return filepath.Join(dataDir, "identity.json")
}

// LoadOrCreate reads identity.json, creating a uuid-based Endpoint ID on first run.
func LoadOrCreate(dataDir string) (string, error) {
	id, err := Load(dataDir)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	generated, err := Generate()
	if err != nil {
		return "", err
	}
	if err := Save(dataDir, generated); err != nil {
		return "", err
	}
	return generated, nil
}

func Load(dataDir string) (string, error) {
	data, err := os.ReadFile(Path(dataDir))
	if err != nil {
		return "", err
	}
	var f File
	if err := json.Unmarshal(data, &f); err != nil {
		return "", fmt.Errorf("parse %s: %w", Path(dataDir), err)
	}
	if err := Validate(f.EndpointID); err != nil {
		return "", fmt.Errorf("invalid endpoint_id in %s: %w", Path(dataDir), err)
	}
	return f.EndpointID, nil
}

func Save(dataDir, endpointID string) error {
	if err := Validate(endpointID); err != nil {
		return err
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return err
	}
	body, err := json.MarshalIndent(File{EndpointID: endpointID}, "", "  ")
	if err != nil {
		return err
	}
	body = append(body, '\n')
	return os.WriteFile(Path(dataDir), body, 0o600)
}

// Generate returns a fresh uuid-scheme Endpoint ID: uuid::<uuid-v4>.
func Generate() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:])
	uuid := h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
	return "uuid::" + uuid, nil
}

var allowedSchemes = map[string]bool{
	"oui": true, "cid": true, "pen": true, "self": true, "user": true,
	"os": true, "ops": true, "uuid": true, "imei": true, "proto": true,
	"doc": true, "fqdn": true,
}

// Validate checks an Endpoint ID against TR-369 §2.2: A-01/R-ARC.2a (format),
// A-02/R-ARC.5 and R-ARC.6 (instance-id), and A-04/R-ARC.3 (reserved OUI and PEN).
func Validate(endpointID string) error {
	if endpointID == "" {
		return errors.New("Endpoint ID must not be empty")
	}
	if strings.TrimSpace(endpointID) != endpointID {
		return errors.New("Endpoint ID must not have leading or trailing whitespace")
	}
	parts := strings.Split(endpointID, ":")
	if len(parts) != 3 {
		return errors.New("format must be authority-scheme:authority-id:instance-id (for example uuid::xxxx or self::name)")
	}
	authorityScheme, authorityId, instanceId := parts[0], parts[1], parts[2]
	if !allowedSchemes[authorityScheme] {
		return fmt.Errorf("unsupported authority-scheme %q", authorityScheme)
	}
	if err := validateInstanceId(instanceId); err != nil {
		return err
	}
	switch authorityScheme {
	case "oui":
		if len(authorityId) != 6 && len(authorityId) != 7 && len(authorityId) != 9 {
			return errors.New("authority-id for the oui scheme must be a 6, 7 or 9 hex digit OUI")
		}
		if !isHex(authorityId) {
			return errors.New("authority-id for the oui scheme must be hexadecimal")
		}
		if strings.EqualFold(authorityId, "00256D") {
			return errors.New("OUI 00256D is reserved for BBF and cannot be used as a controller authority-id (R-ARC.3)")
		}
	case "cid":
		if len(authorityId) != 6 || !isHex(authorityId) {
			return errors.New("authority-id for the cid scheme must be a 6 hex digit CID")
		}
	case "pen":
		if authorityId == "" {
			return errors.New("authority-id for the pen scheme must not be empty")
		}
		if _, err := strconv.ParseUint(authorityId, 10, 64); err != nil {
			return errors.New("authority-id for the pen scheme must be decimal digits")
		}
		if authorityId == "3561" {
			return errors.New("PEN 3561 is reserved for BBF and cannot be used as a controller authority-id (R-ARC.3)")
		}
	case "os", "ops", "uuid", "imei", "fqdn":
		if authorityId != "" {
			return fmt.Errorf("%s scheme requires an empty authority-id (for example %s::%s)", authorityScheme, authorityScheme, instanceId)
		}
		if authorityScheme == "fqdn" && !strings.Contains(instanceId, ".") {
			return errors.New("instance-id for the fqdn scheme must be a valid domain name")
		}
	case "self":
		if len(authorityId) > 6 {
			return errors.New("authority-id for the self scheme must be at most 6 characters")
		}
	case "user", "proto", "doc":
		if len(authorityId) > 6 {
			return fmt.Errorf("authority-id for the %s scheme must be at most 6 characters", authorityScheme)
		}
	}
	return nil
}

// validateInstanceId enforces TR-369 §2.2.2 R-ARC.5 (instance-id may contain
// only ALPHA / DIGIT / '-' / '.' / '_' / pct-encoded characters) and R-ARC.6
// (instance-id must not exceed 50 characters).
func validateInstanceId(instanceId string) error {
	if instanceId == "" {
		return errors.New("instance-id must not be empty")
	}
	if len(instanceId) > 50 {
		return errors.New("instance-id must not exceed 50 characters")
	}
	for i := 0; i < len(instanceId); i++ {
		c := instanceId[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '.', c == '_':
		case c == '%':
			if i+2 >= len(instanceId) || !isHexByte(instanceId[i+1]) || !isHexByte(instanceId[i+2]) {
				return errors.New("instance-id must have two hex digits after %")
			}
			i += 2
		default:
			return fmt.Errorf("instance-id contains invalid character %q (letters, digits, - . _ or percent-encoding only)", string(c))
		}
	}
	return nil
}

func isHex(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isHexByte(s[i]) {
			return false
		}
	}
	return true
}

func isHexByte(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}
