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

func writeGitHubIssueAttr(attrs map[string]any, repo, issueURL string, number int) {
	issues := githubIssueAttrs(attrs)
	issues[repo] = issueURL
	attrs["github_issues"] = issues

	numbers := githubIssueNumberAttrs(attrs)
	numbers[repo] = number
	attrs["github_issue_numbers"] = numbers

	if repo == "" {
		attrs["github_issue"] = issueURL
		attrs["github_issue_number"] = number
		return
	}
	if current, _ := attrs["github_repo"].(string); current == "" {
		attrs["github_repo"] = repo
		if firstURL := issues[repo]; firstURL != "" {
			attrs["github_issue"] = firstURL
		}
		if firstNumber := numbers[repo]; firstNumber > 0 {
			attrs["github_issue_number"] = firstNumber
		}
	}
}

func clearGitHubIssueAttr(attrs map[string]any, repo string) {
	issues := githubIssueAttrs(attrs)
	delete(issues, repo)
	attrs["github_issues"] = issues

	numbers := githubIssueNumberAttrs(attrs)
	delete(numbers, repo)
	attrs["github_issue_numbers"] = numbers

	if current, _ := attrs["github_repo"].(string); current == repo {
		for nextRepo, url := range issues {
			if url != "" && nextRepo != "" {
				attrs["github_repo"] = nextRepo
				attrs["github_issue"] = url
				attrs["github_issue_number"] = numbers[nextRepo]
				return
			}
		}
		delete(attrs, "github_repo")
		delete(attrs, "github_issue")
		delete(attrs, "github_issue_number")
	}
}

func setGitHubPendingAttr(attrs map[string]any, repo string) {
	pending := githubPendingAttrs(attrs)
	pending[repo] = true
	attrs["github_issue_pending"] = pending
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
