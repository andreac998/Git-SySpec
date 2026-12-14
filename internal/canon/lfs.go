package canon

import (
	"bytes"
	"strconv"
	"strings"
)

const lfsVersionHeader = "version https://git-lfs.github.com/spec/v1"

// ParseLFSPointer checks whether data conforms to the canonical Git LFS pointer format.
// Returns (oid, size, true) when detected.
func ParseLFSPointer(data []byte) (string, int64, bool) {
	if len(data) == 0 || len(data) > LFSMaxPointerBytes {
		return "", 0, false
	}
	// Strip optional UTF-8 BOM
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	// Normalize CRLF -> LF
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) < 3 {
		return "", 0, false
	}
	if strings.TrimSpace(lines[0]) != lfsVersionHeader {
		return "", 0, false
	}

	var oid string
	var size int64 = -1
	for _, line := range lines[1:] {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "oid sha256:") {
			cand := strings.TrimPrefix(line, "oid ")
			hexPart := strings.TrimPrefix(cand, "sha256:")
			if len(hexPart) == 64 && isLowerHex(hexPart) {
				oid = cand
			}
		} else if strings.HasPrefix(line, "size ") {
			s := strings.TrimPrefix(line, "size ")
			if v, err := strconv.ParseInt(s, 10, 64); err == nil && v >= 0 {
				size = v
			}
		}
	}
	if oid == "" || size < 0 {
		return "", 0, false
	}
	return oid, size, true
}

func isLowerHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}
