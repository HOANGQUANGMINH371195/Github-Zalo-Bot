package github

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/HOANGQUANGMINH371195/Github-Zalo-Bot/internal/domain"
)

type Formatter struct{}

type baseEvent struct {
	Action     string `json:"action"`
	Ref        string `json:"ref"`
	Repository struct {
		FullName string `json:"full_name"`
		HTMLURL  string `json:"html_url"`
	} `json:"repository"`
	Sender struct {
		Login string `json:"login"`
	} `json:"sender"`
}

func (Formatter) Format(event string, payload []byte) (domain.Notification, error) {
	var base baseEvent
	if err := json.Unmarshal(payload, &base); err != nil {
		return domain.Notification{}, fmt.Errorf("decode webhook: %w", err)
	}
	n := domain.Notification{Event: event, Repository: base.Repository.FullName}
	var err error
	switch event {
	case "ping":
		return n, nil
	case "push":
		n.Message, n.Branch, err = formatPush(payload, n.Repository)
	case "pull_request", "pull_request_review", "pull_request_review_comment":
		n.Message, n.Branch, err = formatPullRequest(event, payload, n.Repository)
	case "create", "delete":
		n.Message, n.Branch, err = formatRefChange(event, payload, n.Repository)
	case "workflow_run", "workflow_job":
		n.Message, n.Branch, err = formatWorkflow(event, payload, n.Repository)
	case "issues", "issue_comment":
		n.Message, err = formatIssue(event, payload, n.Repository)
	case "release":
		n.Message, err = formatRelease(payload, n.Repository)
	default:
		n.Message = formatGeneric(event, base)
	}
	return n, err
}

func formatPush(body []byte, repo string) (string, string, error) {
	var e struct {
		Ref     string `json:"ref"`
		After   string `json:"after"`
		Created bool   `json:"created"`
		Deleted bool   `json:"deleted"`
		Compare string `json:"compare"`
		Pusher  struct {
			Name string `json:"name"`
		} `json:"pusher"`
		Commits    []json.RawMessage `json:"commits"`
		HeadCommit *struct {
			ID      string `json:"id"`
			Message string `json:"message"`
			URL     string `json:"url"`
		} `json:"head_commit"`
	}
	if err := json.Unmarshal(body, &e); err != nil {
		return "", "", err
	}
	if !strings.HasPrefix(e.Ref, "refs/heads/") {
		return "", "", nil
	}
	branch := strings.TrimPrefix(e.Ref, "refs/heads/")
	if e.Created {
		return fmt.Sprintf("[%s] %s đã tạo nhánh %s\n%s", repo, e.Pusher.Name, branch, e.Compare), branch, nil
	}
	if e.Deleted {
		return fmt.Sprintf("[%s] %s đã xóa nhánh %s", repo, e.Pusher.Name, branch), branch, nil
	}
	sha, title, link := shortSHA(e.After), "", e.Compare
	if e.HeadCommit != nil {
		sha, title = shortSHA(e.HeadCommit.ID), oneLine(e.HeadCommit.Message)
		if e.HeadCommit.URL != "" {
			link = e.HeadCommit.URL
		}
	}
	message := fmt.Sprintf("[%s] Push vào %s bởi %s\n%d commit - %s", repo, branch, e.Pusher.Name, len(e.Commits), sha)
	if title != "" {
		message += "\n" + title
	}
	if link != "" {
		message += "\n" + link
	}
	return message, branch, nil
}

func formatPullRequest(event string, body []byte, repo string) (string, string, error) {
	var e struct {
		Action      string `json:"action"`
		Number      int    `json:"number"`
		PullRequest struct {
			Title   string `json:"title"`
			HTMLURL string `json:"html_url"`
			Merged  bool   `json:"merged"`
			User    struct {
				Login string `json:"login"`
			} `json:"user"`
			Head struct {
				Ref string `json:"ref"`
			} `json:"head"`
			Base struct {
				Ref string `json:"ref"`
			} `json:"base"`
		} `json:"pull_request"`
		Review struct {
			State   string `json:"state"`
			HTMLURL string `json:"html_url"`
			User    struct {
				Login string `json:"login"`
			} `json:"user"`
		} `json:"review"`
		Comment struct {
			HTMLURL string `json:"html_url"`
			User    struct {
				Login string `json:"login"`
			} `json:"user"`
		} `json:"comment"`
	}
	if err := json.Unmarshal(body, &e); err != nil {
		return "", "", err
	}
	label, actor, link := "", e.PullRequest.User.Login, e.PullRequest.HTMLURL
	if event == "pull_request_review" {
		label, actor, link = "Review PR: "+e.Review.State, e.Review.User.Login, e.Review.HTMLURL
	}
	if event == "pull_request_review_comment" {
		label, actor, link = "Bình luận review PR", e.Comment.User.Login, e.Comment.HTMLURL
	}
	if event == "pull_request" {
		switch e.Action {
		case "opened":
			label = "PR mới"
		case "reopened":
			label = "PR mở lại"
		case "synchronize":
			label = "PR có commit mới"
		case "ready_for_review":
			label = "PR sẵn sàng review"
		case "closed":
			if e.PullRequest.Merged {
				label = "PR đã merge"
			} else {
				label = "PR đã đóng"
			}
		default:
			return "", e.PullRequest.Base.Ref, nil
		}
	}
	return fmt.Sprintf("%s [%s] #%d\n%s\n%s -> %s - @%s\n%s", label, repo, e.Number, e.PullRequest.Title, e.PullRequest.Head.Ref, e.PullRequest.Base.Ref, actor, link), e.PullRequest.Base.Ref, nil
}

func formatRefChange(event string, body []byte, repo string) (string, string, error) {
	var e struct {
		Ref     string `json:"ref"`
		RefType string `json:"ref_type"`
		Sender  struct {
			Login string `json:"login"`
		} `json:"sender"`
	}
	if err := json.Unmarshal(body, &e); err != nil {
		return "", "", err
	}
	if e.RefType != "branch" {
		return "", "", nil
	}
	verb := "tạo"
	if event == "delete" {
		verb = "xóa"
	}
	return fmt.Sprintf("[%s] @%s đã %s nhánh %s", repo, e.Sender.Login, verb, e.Ref), e.Ref, nil
}

func formatWorkflow(event string, body []byte, repo string) (string, string, error) {
	var e struct {
		Action      string `json:"action"`
		WorkflowRun struct {
			Name       string `json:"name"`
			Conclusion string `json:"conclusion"`
			HTMLURL    string `json:"html_url"`
			HeadBranch string `json:"head_branch"`
			HeadSHA    string `json:"head_sha"`
		} `json:"workflow_run"`
		WorkflowJob struct {
			Name       string `json:"name"`
			Conclusion string `json:"conclusion"`
			HTMLURL    string `json:"html_url"`
			HeadSHA    string `json:"head_sha"`
		} `json:"workflow_job"`
	}
	if err := json.Unmarshal(body, &e); err != nil {
		return "", "", err
	}
	if e.Action != "completed" {
		return "", e.WorkflowRun.HeadBranch, nil
	}
	name, conclusion, link, branch, sha := e.WorkflowRun.Name, e.WorkflowRun.Conclusion, e.WorkflowRun.HTMLURL, e.WorkflowRun.HeadBranch, e.WorkflowRun.HeadSHA
	if event == "workflow_job" {
		name, conclusion, link, sha = e.WorkflowJob.Name, e.WorkflowJob.Conclusion, e.WorkflowJob.HTMLURL, e.WorkflowJob.HeadSHA
	}
	return fmt.Sprintf("[%s] CI %s: %s\n%s - %s\n%s", repo, name, conclusion, branch, shortSHA(sha), link), branch, nil
}

func formatIssue(event string, body []byte, repo string) (string, error) {
	var e struct {
		Action string `json:"action"`
		Issue  struct {
			Number  int    `json:"number"`
			Title   string `json:"title"`
			HTMLURL string `json:"html_url"`
			User    struct {
				Login string `json:"login"`
			} `json:"user"`
		} `json:"issue"`
		Comment struct {
			HTMLURL string `json:"html_url"`
			User    struct {
				Login string `json:"login"`
			} `json:"user"`
		} `json:"comment"`
	}
	if err := json.Unmarshal(body, &e); err != nil {
		return "", err
	}
	actor, label, link := e.Issue.User.Login, "Issue "+e.Action, e.Issue.HTMLURL
	if event == "issue_comment" {
		actor, label, link = e.Comment.User.Login, "Bình luận issue", e.Comment.HTMLURL
	}
	return fmt.Sprintf("%s [%s] #%d bởi @%s\n%s\n%s", label, repo, e.Issue.Number, actor, e.Issue.Title, link), nil
}

func formatRelease(body []byte, repo string) (string, error) {
	var e struct {
		Action  string `json:"action"`
		Release struct {
			Name    string `json:"name"`
			TagName string `json:"tag_name"`
			HTMLURL string `json:"html_url"`
			Author  struct {
				Login string `json:"login"`
			} `json:"author"`
		} `json:"release"`
	}
	if err := json.Unmarshal(body, &e); err != nil {
		return "", err
	}
	return fmt.Sprintf("[%s] Release %s: %s bởi @%s\n%s", repo, e.Action, e.Release.TagName, e.Release.Author.Login, e.Release.HTMLURL), nil
}

func formatGeneric(event string, e baseEvent) string {
	action := e.Action
	if action == "" {
		action = "received"
	}
	actor := e.Sender.Login
	if actor == "" {
		actor = "GitHub"
	}
	return fmt.Sprintf("[%s] %s: %s bởi @%s\n%s", e.Repository.FullName, event, action, actor, e.Repository.HTMLURL)
}

func shortSHA(value string) string {
	if len(value) > 7 {
		return value[:7]
	}
	return value
}
func oneLine(value string) string {
	value = strings.TrimSpace(value)
	if i := strings.IndexByte(value, '\n'); i >= 0 {
		value = value[:i]
	}
	return value
}

var _ domain.EventFormatter = Formatter{}
