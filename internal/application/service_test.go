package application

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
	"time"

	"github.com/HOANGQUANGMINH371195/Github-Zalo-Bot/internal/domain"
)

type fakeZalo struct{ sent chan string }

func (f *fakeZalo) StartQRLogin(context.Context) error { return nil }
func (f *fakeZalo) LoginStatus(context.Context) (domain.LoginStatus, error) {
	return domain.LoginStatus{Status: "connected"}, nil
}
func (f *fakeZalo) LoginWithCredentials(context.Context, json.RawMessage) error { return nil }
func (f *fakeZalo) ExportCredentials(context.Context) (json.RawMessage, error) {
	return json.RawMessage(`{"imei":"x"}`), nil
}
func (f *fakeZalo) Groups(context.Context) ([]domain.Group, error) { return nil, nil }
func (f *fakeZalo) SendGroupMessage(_ context.Context, _ string, m string) error {
	f.sent <- m
	return nil
}
func (f *fakeZalo) Close() error { return nil }

type fakeFormatter struct{}

func (fakeFormatter) Format(event string, _ []byte) (domain.Notification, error) {
	return domain.Notification{Event: event, Repository: "owner/repo", Branch: "main", Message: "hello"}, nil
}

type fakeCodec struct{}

func (fakeCodec) Encode(domain.BotConfig) (string, error) { return "bundle", nil }

func TestHandleWebhook(t *testing.T) {
	z := &fakeZalo{sent: make(chan string, 1)}
	cfg := &domain.BotConfig{Repository: "owner/repo", GroupID: "1", WebhookSecret: "secret", Events: []string{"push"}}
	s := New(z, fakeFormatter{}, fakeCodec{}, cfg)
	defer s.Close()
	payload := []byte(`{}`)
	mac := hmac.New(sha256.New, []byte("secret"))
	_, _ = mac.Write(payload)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if err := s.HandleWebhook("push", "id", sig, payload); err != nil {
		t.Fatal(err)
	}
	select {
	case <-z.sent:
	case <-time.After(time.Second):
		t.Fatal("message not queued")
	}
}

func TestEventGroups(t *testing.T) {
	if !eventAllowed([]string{"pull_request"}, "pull_request_review") { t.Fatal("pull_request should include review events") }
	if !eventAllowed([]string{"workflow_run"}, "workflow_job") { t.Fatal("workflow_run should include workflow_job") }
	if eventAllowed([]string{"push"}, "issues") { t.Fatal("unselected event should not be allowed") }
}
