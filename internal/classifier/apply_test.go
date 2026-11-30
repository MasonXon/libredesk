package classifier

import (
	"strings"
	"testing"
)

// The reason is model output derived from customer content and ends up in note
// HTML, so it must be escaped even though the web UI also sanitises notes.
func TestReasonSuffixEscapesNoteHTML(t *testing.T) {
	got := reasonSuffix(`<img src=x onerror="alert(1)">`)
	if strings.Contains(got, "<img") {
		t.Fatalf("reason HTML was not escaped: %q", got)
	}
	if !strings.Contains(got, "&lt;img") {
		t.Fatalf("escaped reason is missing: %q", got)
	}
}

func TestReasonSuffixTrimsAndBoundsReason(t *testing.T) {
	if got := reasonSuffix("   "); got != "" {
		t.Fatalf("blank reason produced %q", got)
	}

	got := reasonSuffix(strings.Repeat("啊", maxNoteReasonRunes+100))
	if !strings.HasSuffix(got, "…") {
		t.Fatal("a long reason is not truncated")
	}
	// The unchanged prefix plus the truncated reason plus the ellipsis.
	if limit := maxNoteReasonRunes + len([]rune("\n理由：")) + 1; len([]rune(got)) > limit {
		t.Fatalf("reason suffix has %d runes, want at most %d", len([]rune(got)), limit)
	}
}
