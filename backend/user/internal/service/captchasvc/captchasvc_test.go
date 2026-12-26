package captchasvc

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"strconv"
	"strings"
	"testing"
)

func TestGenerateArithmeticAndRenderPNG(t *testing.T) {
	opsSeen := map[string]bool{}
	for range 60 {
		expr, ans, err := generateArithmetic()
		if err != nil {
			t.Fatalf("generateArithmetic failed: %v", err)
		}
		if !strings.HasSuffix(expr, "=?") {
			t.Fatalf("unexpected arithmetic expression: %q", expr)
		}
		switch {
		case strings.Contains(expr, "+"):
			opsSeen["+"] = true
		case strings.Contains(expr, "-"):
			opsSeen["-"] = true
		case strings.Contains(expr, "x"):
			opsSeen["x"] = true
		}
		ansInt, err := strconv.Atoi(ans)
		if err != nil || ansInt <= 0 {
			t.Fatalf("expected positive integer answer, got %q (err=%v)", ans, err)
		}

		dataURI, err := renderArithmeticPNG(expr)
		if err != nil {
			t.Fatalf("renderArithmeticPNG(%q) failed: %v", expr, err)
		}
		const prefix = "data:image/png;base64,"
		if !strings.HasPrefix(dataURI, prefix) {
			t.Fatalf("expected PNG data URI prefix, got %q", dataURI[:min(30, len(dataURI))])
		}
		raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(dataURI, prefix))
		if err != nil {
			t.Fatalf("invalid base64 payload: %v", err)
		}
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("invalid PNG bytes: %v", err)
		}
		b := img.Bounds()
		if b.Dx() != imgWidth || b.Dy() != imgHeight {
			t.Fatalf("unexpected image dimensions: %dx%d, want %dx%d", b.Dx(), b.Dy(), imgWidth, imgHeight)
		}
	}
	if len(opsSeen) != 3 {
		t.Fatalf("expected all 3 arithmetic operators (+/-/x) in 60 samples, got %v", opsSeen)
	}
}

func TestCaptchaIDFormat(t *testing.T) {
	id, err := newCaptchaID()
	if err != nil || !isValidCaptchaID(id) {
		t.Fatalf("newCaptchaID() = (%q, %v), should be valid", id, err)
	}
	for _, bad := range []string{"", "cap_123", "sid_" + strings.Repeat("a", 32), "cap_" + strings.Repeat("G", 32)} {
		if isValidCaptchaID(bad) {
			t.Fatalf("expected %q to be invalid captcha ID", bad)
		}
	}
}
