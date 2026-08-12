package github

import (
	"strings"
	"testing"
)

func TestPush(t *testing.T) {
	payload := []byte(`{"ref":"refs/heads/main","after":"0123456789","compare":"https://github.com/o/r/compare/a...b","pusher":{"name":"minh"},"repository":{"full_name":"o/r"},"commits":[{}],"head_commit":{"id":"0123456789","message":"feat: notify","url":"https://github.com/o/r/commit/1"}}`)
	n, err := (Formatter{}).Format("push", payload)
	if err != nil {
		t.Fatal(err)
	}
	if n.Repository != "o/r" || n.Branch != "main" || !strings.Contains(n.Message, "Push vào main") || !strings.Contains(n.Message, "0123456") {
		t.Fatalf("unexpected notification: %#v", n)
	}
}

func TestMergedPullRequest(t *testing.T) {
	payload := []byte(`{"action":"closed","number":12,"repository":{"full_name":"o/r"},"pull_request":{"title":"Feature","html_url":"https://github.com/o/r/pull/12","merged":true,"user":{"login":"dev"},"head":{"ref":"feat"},"base":{"ref":"main"}}}`)
	n, err := (Formatter{}).Format("pull_request", payload)
	if err != nil {
		t.Fatal(err)
	}
	if n.Branch != "main" || !strings.Contains(n.Message, "PR đã merge") {
		t.Fatalf("unexpected notification: %#v", n)
	}
}

func TestUnknownEventUsesGenericFormatter(t *testing.T) {
	payload := []byte(`{"action":"created","repository":{"full_name":"o/r","html_url":"https://github.com/o/r"},"sender":{"login":"dev"}}`)
	n, err := (Formatter{}).Format("repository_dispatch", payload)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(n.Message, "repository_dispatch") || !strings.Contains(n.Message, "@dev") {
		t.Fatalf("unexpected notification: %#v", n)
	}
}
