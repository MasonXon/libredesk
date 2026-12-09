package main

import (
	"testing"

	"github.com/knadh/stuffbin"
)

func TestParseWebTemplates(t *testing.T) {
	fs, err := stuffbin.NewLocalFS("/",
		"../static/public/web-templates:static/public/web-templates",
	)
	if err != nil {
		t.Fatalf("creating test filesystem: %v", err)
	}
	if _, err := parseWebTemplates(getTmplFuncs(&constants{}, nil, fs), fs); err != nil {
		t.Fatalf("parsing web templates: %v", err)
	}
}
