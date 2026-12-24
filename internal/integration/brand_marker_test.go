package integration

import (
	"strings"
	"testing"

	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
)

func TestBrandedAutoMarkerAndLegacyDetection(t *testing.T) {
	marker := autoMarkerFor("CSGHub")
	if marker != "<!-- CSGHub:auto -->" {
		t.Fatalf("autoMarkerFor() = %q", marker)
	}
	for _, text := range []string{marker, autoMarker, "intro\n" + marker + "\nbody"} {
		if !hasAutoMarker(text, "CSGHub") {
			t.Fatalf("hasAutoMarker(%q) = false", text)
		}
	}
	rememberMarkerBrand("OtherBrand")
	if !hasAutoMarker("<!-- OtherBrand:auto -->\nold reply", "CSGHub") {
		t.Fatal("old brand marker at the start was not detected")
	}
	for _, text := range []string{"plain comment", "<!-- status:auto -->\nnot ours", "intro\n<!-- status:auto -->\nbody", "intro\n<!-- OtherBrand:auto -->\nbody"} {
		if hasAutoMarker(text, "CSGHub") {
			t.Fatalf("hasAutoMarker(%q) = true", text)
		}
	}
}

func TestBrandedConversationMarkerAndLegacyDetection(t *testing.T) {
	const uuid = "8f7e7f0e-1111-2222-3333-444455556666"
	for _, marker := range []string{
		conversationMarker("CSGHub", uuid),
		"<!-- libredesk-conversation:" + uuid + " -->",
	} {
		if !hasAnyConversationMarker(marker, "CSGHub") {
			t.Fatalf("hasAnyConversationMarker(%q) = false", marker)
		}
		if !hasConversationMarker(marker, uuid, "CSGHub") {
			t.Fatalf("hasConversationMarker(%q) = false", marker)
		}
		if hasConversationMarker(marker, "other", "CSGHub") {
			t.Fatalf("marker %q matched another conversation", marker)
		}
	}
	rememberMarkerBrand("OldBrand")
	oldBrand := conversationMarker("OldBrand", uuid)
	if !hasAnyConversationMarker(oldBrand+"\n\nbody", "CSGHub") {
		t.Fatal("old brand marker at the start was not detected")
	}
	if !hasConversationMarker(oldBrand+"\n\nbody", uuid, "CSGHub") {
		t.Fatal("old brand marker did not match its conversation")
	}
	if hasAnyConversationMarker("<!-- status-conversation:"+uuid+" -->\n\nbody", "CSGHub") {
		t.Fatal("unrelated leading conversation comment was treated as a marker")
	}
	if hasAnyConversationMarker("body\n"+conversationMarker("Other", uuid), "CSGHub") {
		t.Fatal("arbitrary conversation comment in the body was treated as a marker")
	}
	if got := autoMarkerFor("Bad--Brand-"); got != "<!-- Bad-Brand:auto -->" {
		t.Fatalf("autoMarkerFor sanitized brand = %q", got)
	}
	if got := conversationMarker("Bad--Brand-", uuid); got != "<!-- Bad-Brand-conversation:"+uuid+" -->" {
		t.Fatalf("conversationMarker sanitized brand = %q", got)
	}
}

func TestIssueDescriptionsUseConfiguredBrand(t *testing.T) {
	conv := cmodels.Conversation{UUID: "8f7e7f0e-1111-2222-3333-444455556666", ReferenceNumber: "192"}
	description := gitlabIssueDescription(conv, "https://desk.example.com", "推理接口返回 502 错误", "body", "CSGHub", false)
	if !strings.Contains(description, "CSGHub 工单：192") {
		t.Fatalf("description does not use the brand:\n%s", description)
	}
	if strings.Contains(strings.ToLower(description), "libredesk") {
		t.Fatalf("description still mentions libredesk:\n%s", description)
	}
	if !hasConversationMarker(description, conv.UUID, "CSGHub") {
		t.Fatalf("description does not carry the branded marker:\n%s", description)
	}
}
