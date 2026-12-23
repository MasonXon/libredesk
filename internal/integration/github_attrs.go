package integration

import (
	"encoding/json"
	"strconv"
)

func firstGitHubIssueAttr(attrs map[string]any) (string, int) {
	issues := githubIssueAttrs(attrs)
	numbers := githubIssueNumberAttrs(attrs)
	for repo, url := range issues {
		if url == "" {
			continue
		}
		if repo == "" {
			repo, _ = attrs["github_repo"].(string)
		}
		if repo == "" {
			continue
		}
		if number := numbers[repo]; number > 0 {
			return repo, number
		}
		if number := githubIssueNumberFromURL(url); number > 0 {
			return repo, number
		}
	}
	return "", 0
}

func githubIssueAttrs(attrs map[string]any) map[string]string {
	issues := map[string]string{}
	if raw, ok := attrs["github_issues"].(map[string]string); ok {
		for repo, url := range raw {
			if url != "" {
				issues[repo] = url
			}
		}
	} else if raw, ok := attrs["github_issues"].(map[string]any); ok {
		for repo, value := range raw {
			if url, ok := value.(string); ok && url != "" {
				issues[repo] = url
			}
		}
	} else if raw, ok := attrs["github_issues"].(string); ok {
		var values map[string]string
		if err := json.Unmarshal([]byte(raw), &values); err == nil {
			for repo, url := range values {
				if url != "" {
					issues[repo] = url
				}
			}
		}
	}
	if url, _ := attrs["github_issue"].(string); url != "" {
		if _, exists := issues[""]; !exists {
			issues[""] = url
		}
	}
	return issues
}

func githubRuleIssueAttrs(attrs map[string]any) map[string]string {
	issues := map[string]string{}
	if raw, ok := attrs["github_rule_issues"].(map[string]string); ok {
		for ruleID, url := range raw {
			if url != "" {
				issues[ruleID] = url
			}
		}
	} else if raw, ok := attrs["github_rule_issues"].(map[string]any); ok {
		for ruleID, value := range raw {
			if url, ok := value.(string); ok && url != "" {
				issues[ruleID] = url
			}
		}
	} else if raw, ok := attrs["github_rule_issues"].(string); ok {
		var values map[string]string
		if err := json.Unmarshal([]byte(raw), &values); err == nil {
			for ruleID, url := range values {
				if url != "" {
					issues[ruleID] = url
				}
			}
		}
	}
	return issues
}

func githubPendingAttrs(attrs map[string]any) map[string]bool {
	pending := map[string]bool{}
	switch raw := attrs["github_issue_pending"].(type) {
	case map[string]bool:
		for repo, value := range raw {
			pending[repo] = value
		}
	case map[string]any:
		for repo, value := range raw {
			pending[repo] = value == true || value == "true"
		}
	case string:
		var values map[string]any
		if err := json.Unmarshal([]byte(raw), &values); err == nil {
			for repo, value := range values {
				pending[repo] = value == true || value == "true"
			}
		} else if raw != "" {
			pending[raw] = true
		}
	}
	return pending
}

func githubIssueNumberAttrs(attrs map[string]any) map[string]int {
	numbers := map[string]int{}
	readNumbers := func(values map[string]any) {
		for repo, value := range values {
			numbers[repo] = attrInt(map[string]any{"n": value}, "n")
		}
	}
	if raw, ok := attrs["github_issue_numbers"].(map[string]int); ok {
		for repo, number := range raw {
			numbers[repo] = number
		}
	} else if raw, ok := attrs["github_issue_numbers"].(map[string]any); ok {
		readNumbers(raw)
	} else if raw, ok := attrs["github_issue_numbers"].(string); ok {
		var values map[string]any
		if err := json.Unmarshal([]byte(raw), &values); err == nil {
			readNumbers(values)
		}
	}
	if number := attrInt(attrs, "github_issue_number"); number > 0 {
		if _, exists := numbers[""]; !exists {
			numbers[""] = number
		}
	}
	return numbers
}

func writeGitHubIssueAttr(attrs map[string]any, repo, issueURL string, number int, linkedKey string) {
	issues := githubIssueAttrs(attrs)
	issues[repo] = issueURL
	attrs["github_issues"] = issues

	numbers := githubIssueNumberAttrs(attrs)
	numbers[repo] = number
	attrs["github_issue_numbers"] = numbers
	writeLegacyGitHubIssue(attrs, repo, issueURL, number)
	setLinkedIssueAttr(attrs, linkedKey, issueURL)
}

func clearGitHubIssueAttr(attrs map[string]any, repo, linkedKey string) {
	removedURL := githubIssueAttrs(attrs)[repo]
	if removedURL == "" {
		if current, _ := attrs["github_repo"].(string); current == repo {
			removedURL, _ = attrs["github_issue"].(string)
		}
	}
	issues := githubIssueAttrs(attrs)
	delete(issues, repo)
	delete(issues, "")
	attrs["github_issues"] = issues

	numbers := githubIssueNumberAttrs(attrs)
	delete(numbers, repo)
	delete(numbers, "")
	attrs["github_issue_numbers"] = numbers

	if current, _ := attrs["github_repo"].(string); current == repo {
		replaced := false
		for nextRepo, url := range issues {
			if url != "" && nextRepo != "" {
				attrs["github_repo"] = nextRepo
				attrs["github_issue"] = url
				attrs["github_issue_number"] = numbers[nextRepo]
				replaced = true
				break
			}
		}
		if !replaced {
			delete(attrs, "github_repo")
			delete(attrs, "github_issue")
			delete(attrs, "github_issue_number")
		}
	}
	refreshLinkedIssueAttr(attrs, linkedKey, removedURL)
}

func setGitHubPendingAttr(attrs map[string]any, repo string) {
	pending := githubPendingAttrs(attrs)
	pending[repo] = true
	attrs["github_issue_pending"] = pending
}

func githubOutboundAttrKey(repo, ruleID string) string {
	if ruleID == "" {
		return repo
	}
	return ruleID
}

func githubPendingAttr(attrs map[string]any, repo, ruleID string) bool {
	return githubPendingAttrs(attrs)[githubOutboundAttrKey(repo, ruleID)]
}

func clearGitHubPendingAttr(attrs map[string]any, repo string) {
	pending := githubPendingAttrs(attrs)
	delete(pending, repo)
	if len(pending) == 0 {
		delete(attrs, "github_issue_pending")
		return
	}
	attrs["github_issue_pending"] = pending
}

func githubIssueNumberFromURL(issueURL string) int {
	match := githubIssueURLRE.FindStringSubmatch(issueURL)
	if len(match) != 2 {
		return 0
	}
	number, err := strconv.Atoi(match[1])
	if err != nil {
		return 0
	}
	return number
}

func writeRuleGitHubIssueAttr(attrs map[string]any, repo, ruleID, issueURL string, number int, linkedKey string) {
	if ruleID == "" {
		writeGitHubIssueAttr(attrs, repo, issueURL, number, linkedKey)
		return
	}
	issues := githubRuleIssueAttrs(attrs)
	issues[ruleID] = issueURL
	attrs["github_rule_issues"] = issues
	writeLegacyGitHubIssue(attrs, repo, issueURL, number)
	setLinkedIssueAttr(attrs, linkedKey, issueURL)
}

func firstRuleGitHubIssueAttr(attrs map[string]any, ruleID string) (string, int) {
	if ruleID == "" {
		return firstGitHubIssueAttr(attrs)
	}
	url := githubRuleIssueAttrs(attrs)[ruleID]
	if url == "" {
		return "", 0
	}
	return url, githubIssueNumberFromURL(url)
}

func writeLegacyGitHubIssue(attrs map[string]any, repo, issueURL string, number int) {
	if current, _ := attrs["github_repo"].(string); current != "" || repo == "" {
		return
	}
	attrs["github_repo"] = repo
	attrs["github_issue"] = issueURL
	if number > 0 {
		attrs["github_issue_number"] = number
	}
}
