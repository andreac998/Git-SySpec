package canon

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"

	"golang.org/x/text/unicode/norm"
)

// FramedFile represents a single normalized file entry in a multi-file/directory spec.
type FramedFile struct {
	RelPath    string // Relative NFC POSIX path within the spec directory
	FileSHA256 string // Lowercase hex SHA-256 of the file
}

// HashMultiFile computes the canonical framing SHA-256 of a multi-file/directory spec.
// Entries are sorted lexicographically by raw UTF-8 bytes of <relPath_NFC_POSIX>,
// then framed strictly as `<relPath_NFC_POSIX>\0<fileSha256>\n`.
func HashMultiFile(entries []FramedFile) string {
	normalized := make([]FramedFile, len(entries))
	for i, e := range entries {
		normalized[i] = FramedFile{
			RelPath:    norm.NFC.String(e.RelPath),
			FileSHA256: e.FileSHA256,
		}
	}
	sort.Slice(normalized, func(i, j int) bool {
		return normalized[i].RelPath < normalized[j].RelPath
	})

	h := sha256.New()
	for _, e := range normalized {
		_, _ = h.Write([]byte(e.RelPath))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(e.FileSHA256))
		_, _ = h.Write([]byte{'\n'})
	}
	return hex.EncodeToString(h.Sum(nil))
}
