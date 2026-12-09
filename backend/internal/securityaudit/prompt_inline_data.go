package securityaudit

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"io"
	"regexp"
	"strings"
)

const (
	// promptInlineImagePlaceholder replaces a stripped base64 image payload.
	// The data URI header stays in place so nothing but verified image bytes
	// leaves the scan.
	promptInlineImagePlaceholder = "[image data omitted]"

	// promptInlineImageMinPayloadChars keeps short payloads in the scan. Only
	// large blobs threaten the shared audit deadline, and a short run of
	// base64-alphabet characters is cheap to scan as ordinary text.
	promptInlineImageMinPayloadChars = 256
)

// inlineImageDataURIPattern finds base64 image data URI candidates embedded in
// plain text, including the JSON-escaped form where "/" is written as "\/".
// Only the header is case-insensitive. The payload (group 1) is limited to the
// standard base64 alphabet with padding only at the end, so prose with spaces
// or punctuation is never captured.
var inlineImageDataURIPattern = regexp.MustCompile(
	`(?i:data:image(?:/|\\/)[a-z0-9][a-z0-9.+-]*(?:;[a-z0-9._+-]+=[a-z0-9._+-]*)*;base64,)[ \t\r\n]*((?:[A-Za-z0-9+/]|\\/)+={0,2})`,
)

// sanitizePromptAuditText prepares one extracted text segment for the prompt
// guard. A base64 payload is replaced by a placeholder only when it decodes,
// as a whole, to a complete PNG/JPEG/GIF/WEBP file (signature and trailer).
// Structured input_image parts are already skipped during extraction. The
// data URI header and everything that is not a verified image stays in the
// scan, and the text is never truncated: an over-long prompt keeps the
// existing fail-closed timeout path.
//
// Accepted residual: only the format signature and trailer are verified, not
// the inner structure. A sender can wrap base64-alphabet text (for example
// words joined by "+") in roughly 20 characters of forged framing and hide it
// from the guard. This is accepted because the sender controls the request
// anyway: instructions can already be base64-encoded or sent as structured
// images, which are not audited at all.
func sanitizePromptAuditText(value string) string {
	if value == "" || !hasInlineBase64Marker(value) {
		return value
	}
	matches := inlineImageDataURIPattern.FindAllStringSubmatchIndex(value, -1)
	if len(matches) == 0 {
		return value
	}
	var out strings.Builder
	last := 0
	for _, match := range matches {
		payloadStart, payloadEnd := match[2], match[3]
		if payloadStart < 0 || !inlineBase64PayloadIsImage(value[payloadStart:payloadEnd]) {
			continue
		}
		_, _ = out.WriteString(value[last:payloadStart])
		_, _ = out.WriteString(promptInlineImagePlaceholder)
		last = payloadEnd
	}
	if last == 0 {
		return value
	}
	_, _ = out.WriteString(value[last:])
	return out.String()
}

// inlineBase64PayloadIsImage strictly decodes the whole payload and requires a
// binary raster image framed by its format signature and trailer. Text-based
// formats such as SVG are deliberately excluded: their decoded content is
// readable markup and must stay in the audit scan.
func inlineBase64PayloadIsImage(payload string) bool {
	if len(payload) < promptInlineImageMinPayloadChars {
		return false
	}
	reader := &inlineBase64Reader{value: payload}
	decoder := base64.NewDecoder(base64.StdEncoding.Strict(), reader)
	var scratch [4096]byte
	var head [16]byte
	var tail [12]byte
	total, headN := 0, 0
	for {
		n, err := decoder.Read(scratch[:])
		if n > 0 {
			if headN < len(head) {
				headN += copy(head[headN:], scratch[:n])
			}
			total += n
			if headN >= 12 && !hasInlineImageSignature(head[:headN]) {
				return false
			}
			if n >= len(tail) {
				copy(tail[:], scratch[n-len(tail):n])
			} else {
				copy(tail[:], tail[n:])
				copy(tail[len(tail)-n:], scratch[:n])
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil || n == 0 {
			return false
		}
	}
	if total < 16 {
		return false
	}
	switch {
	case bytes.HasPrefix(head[:], []byte("\x89PNG\r\n\x1a\n")):
		return bytes.HasSuffix(tail[:], []byte("IEND\xaeB`\x82"))
	case bytes.HasPrefix(head[:], []byte{0xff, 0xd8, 0xff}):
		return bytes.HasSuffix(tail[:], []byte{0xff, 0xd9})
	case bytes.HasPrefix(head[:], []byte("GIF87a")), bytes.HasPrefix(head[:], []byte("GIF89a")):
		return tail[len(tail)-1] == 0x3b
	case bytes.Equal(head[:4], []byte("RIFF")) && bytes.Equal(head[8:12], []byte("WEBP")):
		return uint64(binary.LittleEndian.Uint32(head[4:8])) == uint64(total-8)
	default:
		return false
	}
}

// Unescape JSON slashes as a stream: no decoded image or second base64 copy.
type inlineBase64Reader struct {
	value  string
	offset int
}

func (r *inlineBase64Reader) Read(p []byte) (int, error) {
	if r.offset >= len(r.value) {
		return 0, io.EOF
	}
	n := 0
	for n < len(p) && r.offset < len(r.value) {
		ch := r.value[r.offset]
		r.offset++
		if ch == '\\' && r.offset < len(r.value) && r.value[r.offset] == '/' {
			ch = '/'
			r.offset++
		}
		p[n] = ch
		n++
	}
	return n, nil
}

func hasInlineBase64Marker(value string) bool {
	for len(value) >= len(";base64,") {
		i := strings.IndexByte(value, ';')
		if i < 0 || len(value)-i < len(";base64,") {
			return false
		}
		if strings.EqualFold(value[i:i+len(";base64,")], ";base64,") {
			return true
		}
		value = value[i+1:]
	}
	return false
}

func hasInlineImageSignature(head []byte) bool {
	return bytes.HasPrefix(head, []byte("\x89PNG\r\n\x1a\n")) ||
		bytes.HasPrefix(head, []byte{0xff, 0xd8, 0xff}) ||
		bytes.HasPrefix(head, []byte("GIF87a")) || bytes.HasPrefix(head, []byte("GIF89a")) ||
		(len(head) >= 12 && bytes.Equal(head[:4], []byte("RIFF")) && bytes.Equal(head[8:12], []byte("WEBP")))
}
