package email

import (
	"bytes"
	"strings"
	"testing"

	imodels "github.com/abhinavxd/libredesk/internal/inbox/models"
	"github.com/jhillyerd/enmime/v2"
	"github.com/stretchr/testify/require"
	"github.com/zerodha/logf"
)

const filterTestRaw = "From: Billing Team <Billing@Example.com>\r\n" +
	"To: Support <support@example.com>, Sales <sales@corp.example.net>\r\n" +
	"Cc: manager@example.org\r\n" +
	"Subject: Invoice 42\r\n" +
	"X-Spam-Flag: YES\r\n" +
	"X-Tag: alpha\r\n" +
	"X-Tag: beta\r\n" +
	"\r\nbody"

func filterRule(field, operator, value string) imodels.EmailFilter {
	return imodels.EmailFilter{Enabled: true, Field: field, Operator: operator, Value: value}
}

func headerFilterRule(header, operator, value string) imodels.EmailFilter {
	return imodels.EmailFilter{Enabled: true, Field: imodels.EmailFilterFieldHeader, Header: header, Operator: operator, Value: value}
}

func newFilterTestEmail(t *testing.T, filters imodels.Filters) *Email {
	t.Helper()
	logger := logf.New(logf.Opts{Writer: &bytes.Buffer{}})
	return &Email{filters: filters, filterMatchers: compileFilterMatchers(filters, &logger)}
}

func readFilterTestEnvelope(t *testing.T, raw string) *enmime.Envelope {
	t.Helper()
	envelope, err := enmime.ReadEnvelope(strings.NewReader(raw))
	require.NoError(t, err)
	return envelope
}

func TestMatchFilters(t *testing.T) {
	envelope := readFilterTestEnvelope(t, filterTestRaw)
	tests := []struct {
		name string
		rule imodels.EmailFilter
		want bool
	}{
		{"from contains", filterRule(imodels.EmailFilterFieldFrom, imodels.EmailFilterOperatorContains, "billing@example.com"), true},
		{"from contains is case insensitive", filterRule(imodels.EmailFilterFieldFrom, imodels.EmailFilterOperatorContains, "BILLING"), true},
		{"from equals", filterRule(imodels.EmailFilterFieldFrom, imodels.EmailFilterOperatorEquals, "billing@example.com"), true},
		{"from domain", filterRule(imodels.EmailFilterFieldFrom, imodels.EmailFilterOperatorDomain, "example.com"), true},
		{"from regex", filterRule(imodels.EmailFilterFieldFrom, imodels.EmailFilterOperatorRegex, `(?i)^billing@example\.com$`), true},
		{"from regex uses the original address case", filterRule(imodels.EmailFilterFieldFrom, imodels.EmailFilterOperatorRegex, `^billing@example\.com$`), false},
		{"from exists", filterRule(imodels.EmailFilterFieldFrom, imodels.EmailFilterOperatorExists, ""), true},
		{"from does not contain", filterRule(imodels.EmailFilterFieldFrom, imodels.EmailFilterOperatorContains, "nobody"), false},
		{"from does not equal", filterRule(imodels.EmailFilterFieldFrom, imodels.EmailFilterOperatorEquals, "other@example.com"), false},
		{"from other domain", filterRule(imodels.EmailFilterFieldFrom, imodels.EmailFilterOperatorDomain, "example.net"), false},
		{"from regex does not match", filterRule(imodels.EmailFilterFieldFrom, imodels.EmailFilterOperatorRegex, `^sales@`), false},

		{"to contains", filterRule(imodels.EmailFilterFieldTo, imodels.EmailFilterOperatorContains, "sales@"), true},
		{"to equals", filterRule(imodels.EmailFilterFieldTo, imodels.EmailFilterOperatorEquals, "support@example.com"), true},
		{"to domain", filterRule(imodels.EmailFilterFieldTo, imodels.EmailFilterOperatorDomain, "example.net"), true},
		{"to regex", filterRule(imodels.EmailFilterFieldTo, imodels.EmailFilterOperatorRegex, `sales@corp`), true},
		{"to exists", filterRule(imodels.EmailFilterFieldTo, imodels.EmailFilterOperatorExists, ""), true},
		{"to does not contain", filterRule(imodels.EmailFilterFieldTo, imodels.EmailFilterOperatorContains, "billing@"), false},
		{"to other domain", filterRule(imodels.EmailFilterFieldTo, imodels.EmailFilterOperatorDomain, "example.org"), false},

		{"cc contains", filterRule(imodels.EmailFilterFieldCc, imodels.EmailFilterOperatorContains, "manager"), true},
		{"cc equals", filterRule(imodels.EmailFilterFieldCc, imodels.EmailFilterOperatorEquals, "manager@example.org"), true},
		{"cc domain", filterRule(imodels.EmailFilterFieldCc, imodels.EmailFilterOperatorDomain, "example.org"), true},
		{"cc regex", filterRule(imodels.EmailFilterFieldCc, imodels.EmailFilterOperatorRegex, `^manager@`), true},
		{"cc exists", filterRule(imodels.EmailFilterFieldCc, imodels.EmailFilterOperatorExists, ""), true},
		{"cc does not contain", filterRule(imodels.EmailFilterFieldCc, imodels.EmailFilterOperatorContains, "billing"), false},

		{"subject contains", filterRule(imodels.EmailFilterFieldSubject, imodels.EmailFilterOperatorContains, "invoice"), true},
		{"subject equals", filterRule(imodels.EmailFilterFieldSubject, imodels.EmailFilterOperatorEquals, "invoice 42"), true},
		{"subject domain does not match", filterRule(imodels.EmailFilterFieldSubject, imodels.EmailFilterOperatorDomain, "example.com"), false},
		{"subject regex", filterRule(imodels.EmailFilterFieldSubject, imodels.EmailFilterOperatorRegex, `(?i)^invoice \d+$`), true},
		{"subject exists", filterRule(imodels.EmailFilterFieldSubject, imodels.EmailFilterOperatorExists, ""), true},
		{"subject does not contain", filterRule(imodels.EmailFilterFieldSubject, imodels.EmailFilterOperatorContains, "receipt"), false},
		{"subject does not equal", filterRule(imodels.EmailFilterFieldSubject, imodels.EmailFilterOperatorEquals, "Invoice"), false},

		{"header contains", headerFilterRule("X-Spam-Flag", imodels.EmailFilterOperatorContains, "yes"), true},
		{"header equals", headerFilterRule("X-Spam-Flag", imodels.EmailFilterOperatorEquals, "YES"), true},
		{"header domain does not match", headerFilterRule("X-Spam-Flag", imodels.EmailFilterOperatorDomain, "example.com"), false},
		{"header regex", headerFilterRule("X-Spam-Flag", imodels.EmailFilterOperatorRegex, `^YES$`), true},
		{"header exists", headerFilterRule("X-Spam-Flag", imodels.EmailFilterOperatorExists, ""), true},
		{"missing header exists", headerFilterRule("X-Missing", imodels.EmailFilterOperatorExists, ""), false},
		{"header does not contain", headerFilterRule("X-Spam-Flag", imodels.EmailFilterOperatorContains, "no"), false},
		{"header does not equal", headerFilterRule("X-Spam-Flag", imodels.EmailFilterOperatorEquals, "NO"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newFilterTestEmail(t, imodels.Filters{Enabled: true, Rules: []imodels.EmailFilter{tt.rule}})
			matched, _ := e.matchFilters(envelope)
			require.Equal(t, tt.want, matched)
		})
	}
}

func TestMatchFiltersMultiValueHeader(t *testing.T) {
	envelope := readFilterTestEnvelope(t, filterTestRaw)
	for _, rule := range []imodels.EmailFilter{
		headerFilterRule("X-Tag", imodels.EmailFilterOperatorContains, "bet"),
		headerFilterRule("X-Tag", imodels.EmailFilterOperatorEquals, "beta"),
		headerFilterRule("X-Tag", imodels.EmailFilterOperatorRegex, `^alp`),
	} {
		e := newFilterTestEmail(t, imodels.Filters{Enabled: true, Rules: []imodels.EmailFilter{rule}})
		matched, _ := e.matchFilters(envelope)
		require.True(t, matched, "rule %+v", rule)
	}
}

func TestMatchFiltersRules(t *testing.T) {
	envelope := readFilterTestEnvelope(t, filterTestRaw)
	tests := []struct {
		name    string
		filters imodels.Filters
		want    bool
	}{
		{
			name: "rules are ORed",
			filters: imodels.Filters{Enabled: true, Rules: []imodels.EmailFilter{
				filterRule(imodels.EmailFilterFieldFrom, imodels.EmailFilterOperatorContains, "nobody"),
				filterRule(imodels.EmailFilterFieldSubject, imodels.EmailFilterOperatorContains, "invoice"),
			}},
			want: true,
		},
		{
			name: "disabled rule is ignored",
			filters: imodels.Filters{Enabled: true, Rules: []imodels.EmailFilter{
				{Enabled: false, Field: imodels.EmailFilterFieldFrom, Operator: imodels.EmailFilterOperatorContains, Value: "billing"},
			}},
			want: false,
		},
		{
			name: "disabled filters are ignored",
			filters: imodels.Filters{Enabled: false, Rules: []imodels.EmailFilter{
				filterRule(imodels.EmailFilterFieldFrom, imodels.EmailFilterOperatorContains, "billing"),
			}},
			want: false,
		},
		{
			name:    "empty rules do not match",
			filters: imodels.Filters{Enabled: true, Rules: nil},
			want:    false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newFilterTestEmail(t, tt.filters)
			matched, _ := e.matchFilters(envelope)
			require.Equal(t, tt.want, matched)
		})
	}
}

func TestMatchFiltersSkipsInvalidRegex(t *testing.T) {
	envelope := readFilterTestEnvelope(t, filterTestRaw)
	var logs bytes.Buffer
	logger := logf.New(logf.Opts{Writer: &logs})
	filters := imodels.Filters{Enabled: true, Rules: []imodels.EmailFilter{
		filterRule(imodels.EmailFilterFieldFrom, imodels.EmailFilterOperatorRegex, "("),
		filterRule(imodels.EmailFilterFieldFrom, imodels.EmailFilterOperatorContains, "billing"),
	}}
	e := &Email{filters: filters, filterMatchers: compileFilterMatchers(filters, &logger)}
	matched, _ := e.matchFilters(envelope)
	require.True(t, matched)
	require.Contains(t, logs.String(), "invalid regex")

	e = &Email{filters: imodels.Filters{Enabled: true, Rules: []imodels.EmailFilter{
		filterRule(imodels.EmailFilterFieldFrom, imodels.EmailFilterOperatorRegex, "("),
	}}}
	e.filterMatchers = compileFilterMatchers(e.filters, &logger)
	matched, _ = e.matchFilters(envelope)
	require.False(t, matched)
}

func TestIsReplyMessage(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want bool
	}{
		{
			name: "In-Reply-To",
			raw:  "From: customer@example.com\r\nTo: support@example.com\r\nIn-Reply-To: <parent@example.com>\r\n\r\nbody",
			want: true,
		},
		{
			name: "References",
			raw:  "From: customer@example.com\r\nTo: support@example.com\r\nReferences: <first@example.com> <second@example.com>\r\n\r\nbody",
			want: true,
		},
		{
			name: "plus address",
			raw:  "From: customer@example.com\r\nTo: support+conv-550e8400-e29b-41d4-a716-446655440000@example.com\r\n\r\nbody",
			want: true,
		},
		{
			name: "new message",
			raw:  "From: customer@example.com\r\nTo: support@example.com\r\nSubject: New request\r\n\r\nbody",
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, isReplyMessage(readFilterTestEnvelope(t, tt.raw)))
		})
	}
}

func TestGetCurrentConfigKeepsFilters(t *testing.T) {
	filters := imodels.Filters{Enabled: true, Rules: []imodels.EmailFilter{
		filterRule(imodels.EmailFilterFieldFrom, imodels.EmailFilterOperatorContains, "spam.example"),
	}}
	e := &Email{filters: filters}
	require.Equal(t, filters, e.getCurrentConfig().Filters)
}
