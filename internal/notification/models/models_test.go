package models

import (
	"slices"
	"testing"
)

func TestDefaultEnabled(t *testing.T) {
	tests := []struct {
		name  string
		nType NotificationType
		want  bool
	}{
		{"assignment", NotificationTypeAssignment, true},
		{"mention", NotificationTypeMention, true},
		{"new reply", NotificationTypeNewReply, false},
		{"new reply participating", NotificationTypeNewReplyParticipating, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := DefaultEnabled(tt.nType); got != tt.want {
				t.Fatalf("DefaultEnabled(%q) = %v, want %v", tt.nType, got, tt.want)
			}
		})
	}
}

func TestNotificationChannelsIncludesFeishu(t *testing.T) {
	if !slices.Contains(NotificationChannels, NotificationChannelFeishu) {
		t.Fatalf("NotificationChannels = %v, want feishu", NotificationChannels)
	}
}
