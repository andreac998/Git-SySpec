package canon

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"unicode/utf8"
)

const (
	// BinarySniffLimit is the number of leading bytes checked for NUL (0x00).
	BinarySniffLimit = 8192
	// ChunkSize controls streaming read memory footprint (O(1) constant memory).
	ChunkSize = 32 * 1024
	// LFSMaxPointerBytes is the upper bound for a canonical Git LFS pointer file.
	LFSMaxPointerBytes = 1024
)

// HashResult holds the canonical SHA-256 and classification metadata of a single file/blob.
type HashResult struct {
	SHA256       string
	IsBinary     bool
	Size         int64
	IsLFSPointer bool
	LFSOID       string
	LFSSize      int64
}

// HashFile streams a file from disk into HashStream with constant O(1) memory.
func HashFile(path string) (HashResult, error) {
	f, err := os.Open(path)
	if err != nil {
		return HashResult{}, err
	}
	defer f.Close()
	return HashStream(f)
}

// HashStream computes the deterministic canonical SHA-256 in a single streaming pass.
//
// Rules:
//   - Checks first 8192 bytes for NUL (0x00) and validates UTF-8 across the full stream
//     (correctly handling multi-byte UTF-8 sequences split across chunk boundaries).
//   - If text (no NUL in first 8 KB && valid UTF-8): strips leading UTF-8 BOM (\uFEFF),
//     normalizes CRLF -> LF (including across chunk boundaries), and hashes normalized UTF-8.
//   - Otherwise (binary): hashes raw bytes unaltered.
//   - 0-byte streams hash cleanly to SHA-256("").
//   - Recognizes canonical Git LFS pointer headers (LFS_POINTER_DETECTED).
func HashStream(r io.Reader) (HashResult, error) {
	rawHasher := sha256.New()
	textHasher := sha256.New()

	buf := make([]byte, ChunkSize)
	normBuf := make([]byte, 0, ChunkSize+2)

	var totalBytes int64
	hasNulInFirst8KB := false
	validUTF8 := true

	// UTF-8 incomplete multi-byte carry across chunk boundaries (max 3 bytes).
	var utf8Tail [4]byte
	utf8TailLen := 0

	// Leading UTF-8 BOM accumulator (first 3 bytes).
	var bomBuf [3]byte
	bomLen := 0
	bomResolved := false

	// Trailing '\r' carry across chunk boundaries for CRLF -> LF normalization.
	pendingCR := false

	// Capture head up to LFSMaxPointerBytes for LFS pointer detection.
	headCap := make([]byte, 0, LFSMaxPointerBytes)

	writeTextNormalized := func(data []byte) {
		if len(data) == 0 {
			return
		}
		normBuf = normBuf[:0]
		for _, b := range data {
			if pendingCR {
				if b == '\n' {
					normBuf = append(normBuf, '\n')
					pendingCR = false
					continue
				}
				normBuf = append(normBuf, '\r')
				if b == '\r' {
					pendingCR = true
				} else {
					normBuf = append(normBuf, b)
					pendingCR = false
				}
				continue
			}
			if b == '\r' {
				pendingCR = true
			} else {
				normBuf = append(normBuf, b)
			}
		}
		if len(normBuf) > 0 {
			_, _ = textHasher.Write(normBuf)
		}
	}

	feedText := func(chunk []byte) {
		if len(chunk) == 0 {
			return
		}
		if !bomResolved {
			need := 3 - bomLen
			take := len(chunk)
			if take > need {
				take = need
			}
			copy(bomBuf[bomLen:], chunk[:take])
			bomLen += take
			chunk = chunk[take:]
			if bomLen == 3 {
				bomResolved = true
				if !(bomBuf[0] == 0xEF && bomBuf[1] == 0xBB && bomBuf[2] == 0xBF) {
					writeTextNormalized(bomBuf[:3])
				}
			}
		}
		if len(chunk) > 0 {
			writeTextNormalized(chunk)
		}
	}

	validateUTF8Chunk := func(chunk []byte) {
		if !validUTF8 || len(chunk) == 0 {
			return
		}
		var data []byte
		if utf8TailLen > 0 {
			data = make([]byte, utf8TailLen+len(chunk))
			copy(data, utf8Tail[:utf8TailLen])
			copy(data[utf8TailLen:], chunk)
			utf8TailLen = 0
		} else {
			data = chunk
		}
		i := 0
		for i < len(data) {
			if data[i] < utf8.RuneSelf {
				i++
				continue
			}
			if !utf8.FullRune(data[i:]) {
				rem := len(data) - i
				if rem <= len(utf8Tail) {
					copy(utf8Tail[:], data[i:])
					utf8TailLen = rem
				} else {
					validUTF8 = false
				}
				return
			}
			r, size := utf8.DecodeRune(data[i:])
			if r == utf8.RuneError && size == 1 {
				validUTF8 = false
				return
			}
			i += size
		}
	}

	for {
		n, readErr := r.Read(buf)
		if n > 0 {
			chunk := buf[:n]

			// 1. Raw binary hash
			_, _ = rawHasher.Write(chunk)

			// 2. Capture leading bytes for LFS detection
			if len(headCap) < LFSMaxPointerBytes {
				remain := LFSMaxPointerBytes - len(headCap)
				if n < remain {
					remain = n
				}
				headCap = append(headCap, chunk[:remain]...)
			}

			// 3. Check for NUL bytes within first 8192 bytes
			if !hasNulInFirst8KB && totalBytes < BinarySniffLimit {
				checkLimit := int64(n)
				if totalBytes+checkLimit > BinarySniffLimit {
					checkLimit = BinarySniffLimit - totalBytes
				}
				for i := int64(0); i < checkLimit; i++ {
					if chunk[i] == 0x00 {
						hasNulInFirst8KB = true
						break
					}
				}
			}

			// 4. Streaming UTF-8 validation & text-normalized hash (skip work once classified binary)
			if !hasNulInFirst8KB && validUTF8 {
				validateUTF8Chunk(chunk)
				if validUTF8 {
					feedText(chunk)
				}
			}

			totalBytes += int64(n)
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return HashResult{}, readErr
		}
	}

	// Trailing incomplete UTF-8 sequence at EOF invalidates UTF-8.
	if utf8TailLen > 0 {
		validUTF8 = false
	}

	isBinary := hasNulInFirst8KB || !validUTF8
	res := HashResult{
		IsBinary: isBinary,
		Size:     totalBytes,
	}

	if isBinary {
		res.SHA256 = hex.EncodeToString(rawHasher.Sum(nil))
		return res, nil
	}

	// Flush pending BOM buffer (<3 bytes total file) and pending trailing '\r'.
	if !bomResolved && bomLen > 0 {
		writeTextNormalized(bomBuf[:bomLen])
	}
	if pendingCR {
		_, _ = textHasher.Write([]byte{'\r'})
	}
	res.SHA256 = hex.EncodeToString(textHasher.Sum(nil))

	// Check for canonical Git LFS pointer header.
	if totalBytes > 0 && totalBytes <= LFSMaxPointerBytes {
		if oid, lfsSize, ok := ParseLFSPointer(headCap); ok {
			res.IsLFSPointer = true
			res.LFSOID = oid
			res.LFSSize = lfsSize
		}
	}

	return res, nil
}
