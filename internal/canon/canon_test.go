package canon

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func TestHashStreamTextNormalization(t *testing.T) {
	lf := "line1\nline2\n€-utf8\n"
	crlfWithBOM := "\xEF\xBB\xBFline1\r\nline2\r\n€-utf8\r\n"

	hLF, err := HashStream(strings.NewReader(lf))
	if err != nil {
		t.Fatal(err)
	}
	hCRLF, err := HashStream(strings.NewReader(crlfWithBOM))
	if err != nil {
		t.Fatal(err)
	}
	if hLF.IsBinary || hCRLF.IsBinary {
		t.Fatalf("expected text classification, got LF=%v CRLF=%v", hLF.IsBinary, hCRLF.IsBinary)
	}
	if hLF.SHA256 != hCRLF.SHA256 {
		t.Fatalf("BOM+CRLF hash mismatch: LF=%s CRLF=%s", hLF.SHA256, hCRLF.SHA256)
	}
}

func TestHashStreamChunkBoundaries(t *testing.T) {
	// Place CRLF strictly across the 32KB chunk boundary AND a 3-byte UTF-8 char across 8KB boundary.
	var lfBuf, crlfBuf bytes.Buffer
	prefix := bytes.Repeat([]byte("a"), 8190) // 8190 + 3-byte "€" crosses 8192
	lfBuf.Write(prefix)
	lfBuf.WriteString("€")
	crlfBuf.Write(prefix)
	crlfBuf.WriteString("€")

	pad := bytes.Repeat([]byte("b"), ChunkSize-8194)
	lfBuf.Write(pad)
	crlfBuf.Write(pad)

	// Now at byte ChunkSize-1: write '\r' at end of chunk 0 and '\n' at start of chunk 1
	lfBuf.WriteString("\ntail\n")
	crlfBuf.WriteString("\r\ntail\r\n")

	r1, err := HashStream(bytes.NewReader(lfBuf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	r2, err := HashStream(bytes.NewReader(crlfBuf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if r1.IsBinary || r2.IsBinary {
		t.Fatalf("multi-byte UTF-8 across 8KB boundary misclassified as binary")
	}
	if r1.SHA256 != r2.SHA256 {
		t.Fatalf("CRLF across 32KB chunk boundary mismatch: %s vs %s", r1.SHA256, r2.SHA256)
	}
}

func TestHashStreamBinaryAndZeroByte(t *testing.T) {
	// 0-byte file
	empty, err := HashStream(bytes.NewReader(nil))
	if err != nil {
		t.Fatal(err)
	}
	wantEmpty := sha256.Sum256(nil)
	if empty.SHA256 != hex.EncodeToString(wantEmpty[:]) {
		t.Fatalf("0-byte hash mismatch: got %s", empty.SHA256)
	}

	// Binary with NUL byte + CRLF must NOT normalize CRLF
	rawBin := []byte("HDR\x00line1\r\nline2\r\n")
	binRes, err := HashStream(bytes.NewReader(rawBin))
	if err != nil {
		t.Fatal(err)
	}
	if !binRes.IsBinary {
		t.Fatalf("expected binary classification for NUL byte stream")
	}
	wantBin := sha256.Sum256(rawBin)
	if binRes.SHA256 != hex.EncodeToString(wantBin[:]) {
		t.Fatalf("binary hash modified raw bytes: got %s want %s", binRes.SHA256, hex.EncodeToString(wantBin[:]))
	}

	// Invalid UTF-8 bytes without NUL must also be classified binary
	invalidUTF8 := []byte{0xFF, 0xFE, 0x0D, 0x0A}
	invRes, err := HashStream(bytes.NewReader(invalidUTF8))
	if err != nil {
		t.Fatal(err)
	}
	if !invRes.IsBinary {
		t.Fatalf("expected binary classification for invalid UTF-8")
	}
}

func TestHashStreamLFSPointer(t *testing.T) {
	ptrLF := "version https://git-lfs.github.com/spec/v1\noid sha256:4d7a214614ab2935c943f9e0ff69d22eadbb8f32b1258daaa5e2ca24d17e2393\nsize 12345\n"
	ptrCRLF := strings.ReplaceAll(ptrLF, "\n", "\r\n")

	r1, err := HashStream(strings.NewReader(ptrLF))
	if err != nil {
		t.Fatal(err)
	}
	r2, err := HashStream(strings.NewReader(ptrCRLF))
	if err != nil {
		t.Fatal(err)
	}
	if !r1.IsLFSPointer || !r2.IsLFSPointer {
		t.Fatalf("expected LFS pointer detection")
	}
	if r1.SHA256 != r2.SHA256 {
		t.Fatalf("LFS pointer hash not cross-OS deterministic: %s vs %s", r1.SHA256, r2.SHA256)
	}
	if r1.LFSSize != 12345 {
		t.Fatalf("unexpected LFS size: %d", r1.LFSSize)
	}
}

func TestMultiFileFramingAndFilters(t *testing.T) {
	e1 := []FramedFile{
		{RelPath: "b.md", FileSHA256: "2222"},
		{RelPath: "a.md", FileSHA256: "1111"},
	}
	e2 := []FramedFile{
		{RelPath: "a.md", FileSHA256: "1111"},
		{RelPath: "b.md", FileSHA256: "2222"},
	}
	h1 := HashMultiFile(e1)
	h2 := HashMultiFile(e2)
	if h1 != h2 {
		t.Fatalf("multi-file framing not order-independent: %s vs %s", h1, h2)
	}

	// Verify exact framing bytes: <relPath>\0<sha>\n
	wantRaw := sha256.Sum256([]byte("a.md\x001111\nb.md\x002222\n"))
	if h1 != hex.EncodeToString(wantRaw[:]) {
		t.Fatalf("framing mismatch: got %s want %s", h1, hex.EncodeToString(wantRaw[:]))
	}

	f1 := DefaultFilterRules()
	f2 := DefaultFilterRules()
	f2.Exclude = append(f2.Exclude, "**/*.draft.md")
	if f1.Fingerprint() == f2.Fingerprint() {
		t.Fatalf("expected different filter fingerprints when exclude rules change")
	}
	if !f1.Matches("specs/auth.md") || f1.Matches("specs/.DS_Store") || f1.Matches("specs/temp.tmp") {
		t.Fatalf("default filter matching behaved unexpectedly")
	}
}

func TestMatchesSharedRulesNegation(t *testing.T) {
	// Even when sorted (!pattern comes before positive glob), negation must override positive match
	rules := []string{"!internal/cli/cmd_mark.go", "internal/cli/**", "go.mod"}

	if !MatchesSharedRules(rules, "go.mod") {
		t.Fatalf("expected go.mod to be shared")
	}
	if !MatchesSharedRules(rules, "internal/cli/app.go") {
		t.Fatalf("expected internal/cli/app.go to be shared")
	}
	if MatchesSharedRules(rules, "internal/cli/cmd_mark.go") {
		t.Fatalf("expected !internal/cli/cmd_mark.go negation to override shared rule")
	}
	if MatchesSharedRules(rules, "internal/canon/hasher.go") {
		t.Fatalf("expected unrelated file not to be shared")
	}
}
