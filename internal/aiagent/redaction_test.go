package aiagent

import "testing"

func TestRedactAssistantReply(t *testing.T) {
	in := "Contact alice@example.com at 10.0.0.1 or 13800138000."
	want := "Contact [邮箱已脱敏] at [IP已脱敏] or [电话已脱敏]."
	if got := redactAssistantReply(in); got != want {
		t.Fatalf("redactAssistantReply = %q, want %q", got, want)
	}

	const plain = "Your order shipped today."
	if got := redactAssistantReply(plain); got != plain {
		t.Fatalf("plain reply changed: %q", got)
	}
}
