package main

import appversion "github.com/abhinavxd/libredesk/internal/version"

const legalRepoURL = "https://github.com/MasonXon/libredesk"

func legalRef(v string) string {
	if len(v) > 1 && v[0] == 'v' && v[1] >= '0' && v[1] <= '9' {
		return v
	}
	return "main"
}

func sourceURL() string {
	return legalRepoURL + "/tree/" + legalRef(appversion.Version)
}

func licenseURL() string {
	return legalRepoURL + "/blob/" + legalRef(appversion.Version) + "/LICENSE"
}

func noticeURL() string {
	return legalRepoURL + "/blob/" + legalRef(appversion.Version) + "/NOTICE"
}
