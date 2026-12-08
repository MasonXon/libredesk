package integration

import "encoding/json"

func gitLabIssueAttrs(attrs map[string]any) map[string]string {
	issues := map[string]string{}
	switch raw := attrs["gitlab_issues"].(type) {
	case map[string]string:
		for project, url := range raw {
			if url != "" {
				issues[project] = url
			}
		}
	case map[string]any:
		for project, value := range raw {
			if url, ok := value.(string); ok && url != "" {
				issues[project] = url
			}
		}
	case string:
		var values map[string]string
		if err := json.Unmarshal([]byte(raw), &values); err == nil {
			for project, url := range values {
				if url != "" {
					issues[project] = url
				}
			}
		}
	}
	if url, _ := attrs["gitlab_issue"].(string); url != "" {
		if _, exists := issues[""]; !exists {
			issues[""] = url
		}
	}
	return issues
}

func firstGitLabIssueAttr(attrs map[string]any) (string, string) {
	issues := gitLabIssueAttrs(attrs)
	if url := issues[""]; url != "" {
		if project, _ := attrs["gitlab_project"].(string); project != "" {
			return project, url
		}
	}
	for project, url := range issues {
		if project != "" && url != "" {
			return project, url
		}
	}
	return "", ""
}
