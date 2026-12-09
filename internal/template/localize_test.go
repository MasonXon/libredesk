package template

import (
	"os"
	"strings"
	"testing"
	"text/template"

	goi18n "github.com/knadh/go-i18n"
)

func testTranslationFuncs(t *testing.T) template.FuncMap {
	t.Helper()
	raw, err := os.ReadFile("../../i18n/zh-CN.json")
	if err != nil {
		t.Fatal(err)
	}
	i18n, err := goi18n.New(raw)
	if err != nil {
		t.Fatal(err)
	}
	return template.FuncMap{
		"T":         TranslationFunc(i18n),
		"RootURL":   func() string { return "https://example.com" },
		"BrandName": func() string { return "Agent" },
	}
}

func TestLocalizeBuiltinNotificationTemplate(t *testing.T) {
	funcs := testTranslationFuncs(t)
	body := `<p>Hi {{ .Recipient.FirstName }},</p>
<p>A new conversation has been assigned to you</p>

<p>Reference</p>
<p>{{ .Conversation.ReferenceNumber }}</p>
<p>Subject</p>
<p>{{ .Conversation.Subject }}</p>

<p>
    <a href="{{ RootURL }}/inboxes/assigned/conversation/{{ .Conversation.UUID }}">View conversation</a>
</p>

<p>Best regards,<br>{{ BrandName }}</p>`
	localized := localizeBuiltinTemplate(TmplConversationAssigned, body)
	if !strings.Contains(localized, `{{ T "notification.template.assigned" }}`) {
		t.Fatalf("built-in copy was not localized: %s", localized)
	}
	if !strings.Contains(localized, `{{ T "notification.template.reference" }}`) || !strings.Contains(localized, "{{ RootURL }}") {
		t.Fatalf("template actions were rewritten: %s", localized)
	}

	got, err := renderLocalizedStringForTest(localized, funcs)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"你好 Agent,", "有新会话分配给你", "会话编号", "查看会话", "此致，"} {
		if !strings.Contains(got, want) {
			t.Fatalf("rendered template missing %q: %s", want, got)
		}
	}
}

func TestLocalizeBuiltinTemplateReplacesAuthorNames(t *testing.T) {
	funcs := testTranslationFuncs(t)
	body := `<p>Hi {{ .Recipient.FirstName }},</p>
<p>{{ .Author.FullName }} replied to a conversation assigned to you</p>`
	localized := localizeBuiltinTemplate(TmplNewReply, body)
	if !strings.Contains(localized, `"author" .Author.FullName`) {
		t.Fatalf("author action was not preserved: %s", localized)
	}
	got, err := renderLocalizedStringForTest(localized, funcs)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "张三 回复了分配给你的会话") {
		t.Fatalf("author name was not interpolated: %s", got)
	}
	if strings.Contains(got, "{{ .Author.FullName }}") {
		t.Fatalf("raw template action leaked into content: %s", got)
	}
}

func TestLocalizeBuiltinTemplateReplacesMentionedBy(t *testing.T) {
	funcs := testTranslationFuncs(t)
	body := `<p>Hi {{ .Recipient.FirstName }},</p>
<p>{{ .MentionedBy.FullName }} mentioned you in a private note</p>
<p>You were mentioned on this conversation.</p>`
	localized := localizeBuiltinTemplate(TmplMentioned, body)
	got, err := renderLocalizedStringForTest(localized, funcs)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "李四 在内部备注中提到了你") {
		t.Fatalf("mentioned-by name was not interpolated: %s", got)
	}
	if strings.Contains(got, "{{ .MentionedBy.FullName }}") {
		t.Fatalf("raw template action leaked into content: %s", got)
	}
}

func TestLocalizeBuiltinCSATTemplate(t *testing.T) {
	funcs := testTranslationFuncs(t)
	body := `<p>How was your experience?</p>
<p>Conversation #{{ .Conversation.ReferenceNumber }} has been resolved.</p>
<p>We would love to hear how it went.</p>
<span>Poor</span>
<span>Excellent</span>`
	localized := localizeBuiltinTemplate(TmplCSATRequest, body)
	got, err := renderLocalizedStringForTest(localized, funcs)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"你对本次体验如何评价？", "你的会话 #C-42 已解决。", "我们很想听听你的体验。", "差", "非常好"} {
		if !strings.Contains(got, want) {
			t.Fatalf("rendered CSAT template missing %q: %s", want, got)
		}
	}
}

func TestLocalizeBuiltinSubject(t *testing.T) {
	funcs := testTranslationFuncs(t)
	subject := "{{ .MentionedBy.FullName }} mentioned you in conversation #{{ .Conversation.ReferenceNumber }}"
	localized := localizeBuiltinSubject(TmplMentioned, subject)
	if !strings.Contains(localized, `"author" .MentionedBy.FullName`) {
		t.Fatalf("subject author action was not preserved: %s", localized)
	}
	got, err := renderLocalizedStringForTest(localized, funcs)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "李四 在会话 #C-42 中提到了你") {
		t.Fatalf("subject was not localized: %s", got)
	}
}

func TestLocalizeBuiltinTemplateLeavesCustomCopyUntouched(t *testing.T) {
	body := `<p>Hi {{ .Recipient.FirstName }}, custom wording</p>`
	if got := localizeBuiltinTemplate("Custom notification", body); got != body {
		t.Fatalf("custom template changed: %s", got)
	}
	if got := localizeBuiltinTemplate(TmplConversationAssigned, body); !strings.Contains(got, "custom wording") {
		t.Fatalf("unknown built-in wording was replaced: %s", got)
	}
}

func renderLocalizedStringForTest(body string, funcs template.FuncMap) (string, error) {
	tmpl, err := template.New("notification").Funcs(funcs).Parse(body)
	if err != nil {
		return "", err
	}
	data := map[string]any{
		"Recipient":    map[string]any{"FirstName": "Agent"},
		"Conversation": map[string]any{"UUID": "conversation-a", "ReferenceNumber": "C-42", "Subject": "Account"},
		"Author":       map[string]any{"FullName": "张三"},
		"MentionedBy":  map[string]any{"FullName": "李四"},
	}
	var out strings.Builder
	if err := tmpl.Execute(&out, data); err != nil {
		return "", err
	}
	return out.String(), nil
}
