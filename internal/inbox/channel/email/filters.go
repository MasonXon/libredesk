package email

import (
	"regexp"
	"strings"

	imodels "github.com/abhinavxd/libredesk/internal/inbox/models"
	"github.com/jhillyerd/enmime/v2"
	"github.com/zerodha/logf"
)

type filterMatcher struct {
	field    string
	header   string
	operator string
	value    string
	re       *regexp.Regexp
}

func compileFilterMatchers(cfg imodels.Filters, lo *logf.Logger) []filterMatcher {
	matchers := make([]filterMatcher, 0, len(cfg.Rules))
	for _, rule := range cfg.Rules {
		if !rule.Enabled {
			continue
		}
		matcher := filterMatcher{
			field:    rule.Field,
			header:   strings.TrimSpace(rule.Header),
			operator: rule.Operator,
			value:    rule.Value,
		}
		if matcher.operator == imodels.EmailFilterOperatorRegex {
			re, err := regexp.Compile(matcher.value)
			if err != nil {
				lo.Warn("ignoring inbox filter with invalid regex", "field", matcher.field, "header", matcher.header, "value", matcher.value, "error", err)
				continue
			}
			matcher.re = re
		}
		matchers = append(matchers, matcher)
	}
	return matchers
}

func (e *Email) matchFilters(env *enmime.Envelope) (bool, *filterMatcher) {
	if !e.filters.Enabled {
		return false, nil
	}
	for i := range e.filterMatchers {
		matcher := &e.filterMatchers[i]
		values, exists := filterValues(env, matcher)
		if matcher.operator == imodels.EmailFilterOperatorExists {
			if exists {
				return true, matcher
			}
			continue
		}
		for _, value := range values {
			if matchesFilterValue(value, matcher) {
				return true, matcher
			}
		}
	}
	return false, nil
}

func filterValues(env *enmime.Envelope, matcher *filterMatcher) (values []string, exists bool) {
	switch matcher.field {
	case imodels.EmailFilterFieldFrom, imodels.EmailFilterFieldTo, imodels.EmailFilterFieldCc:
		addresses := parseHeaderAddresses(env, matcher.field)
		values = make([]string, 0, len(addresses))
		for _, address := range addresses {
			if address == "" {
				continue
			}
			values = append(values, address)
		}
		return values, len(values) > 0
	case imodels.EmailFilterFieldSubject:
		subject := env.GetHeader("Subject")
		if strings.TrimSpace(subject) == "" {
			return nil, false
		}
		return []string{subject}, true
	case imodels.EmailFilterFieldHeader:
		values = env.GetHeaderValues(matcher.header)
		return values, len(values) > 0
	default:
		return nil, false
	}
}

func matchesFilterValue(value string, matcher *filterMatcher) bool {
	switch matcher.operator {
	case imodels.EmailFilterOperatorContains:
		return strings.Contains(strings.ToLower(value), strings.ToLower(matcher.value))
	case imodels.EmailFilterOperatorEquals:
		return strings.EqualFold(value, matcher.value)
	case imodels.EmailFilterOperatorDomain:
		return matchesDomain(value, matcher.value)
	case imodels.EmailFilterOperatorRegex:
		return matcher.re != nil && matcher.re.MatchString(value)
	default:
		return false
	}
}

func matchesDomain(value, domain string) bool {
	at := strings.LastIndex(value, "@")
	if at < 0 || at == len(value)-1 {
		return false
	}
	valueDomain := strings.ToLower(value[at+1:])
	domain = strings.ToLower(domain)
	return valueDomain == domain || strings.HasSuffix(valueDomain, "."+domain)
}
