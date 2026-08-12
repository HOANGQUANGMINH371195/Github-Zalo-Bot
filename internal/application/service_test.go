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

type fakeZalo struct {
	sent             chan string
	loginCredentials json.RawMessage
	status           string
}

func (f *fakeZalo) StartQRLogin(context.Context) error { return nil }
func (f *fakeZalo) LoginStatus(context.Context) (domain.LoginStatus, error) {
	status := f.status
	if status == "" {
		status = "connected"
	}
	return domain.LoginStatus{Status: status}, nil
}
func (f *fakeZalo) LoginWithCredentials(_ context.Context, credentials json.RawMessage) error {
	f.loginCredentials = append(json.RawMessage(nil), credentials...)
	return nil
}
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

type fakeCodec struct{ encoded domain.BotConfig }

func (f *fakeCodec) Encode(config domain.BotConfig) (string, error) {
	f.encoded = config
	return "bundle", nil
}

func TestHandleWebhook(t *testing.T) {
	z := &fakeZalo{sent: make(chan string, 1)}
	cfg := &domain.BotConfig{Repository: "owner/repo", GroupID: "1", WebhookSecret: "secret", Events: []string{"push"}}
	s := New(z, fakeFormatter{}, &fakeCodec{}, cfg)
	defer s.Close()
	payload := []byte(`{}`)
	mac := hmac.New(sha256.New, []byte("secret"))
	_, _ = mac.Write(payload)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if err := s.HandleWebhook(context.Background(), "push", "id", sig, payload); err != nil {
		t.Fatal(err)
	}
	select {
	case <-z.sent:
	case <-time.After(time.Second):
		t.Fatal("message not queued")
	}
}

func TestEventGroups(t *testing.T) {
	if !eventAllowed([]string{"pull_request"}, "pull_request_review") {
		t.Fatal("pull_request should include review events")
	}
	if !eventAllowed([]string{"workflow_run"}, "workflow_job") {
		t.Fatal("workflow_run should include workflow_job")
	}
	if eventAllowed([]string{"push"}, "issues") {
		t.Fatal("unselected event should not be allowed")
	}
}

func TestHandleWebhookRejectsUnavailableZaloSoRelayCanRetry(t *testing.T) {
	z := &fakeZalo{sent: make(chan string, 1), status: "login_required"}
	cfg := &domain.BotConfig{Repository: "owner/repo", GroupID: "1", WebhookSecret: "secret", Events: []string{"push"}}
	s := New(z, fakeFormatter{}, &fakeCodec{}, cfg)
	defer s.Close()
	payload := []byte(`{}`)
	mac := hmac.New(sha256.New, []byte("secret"))
	_, _ = mac.Write(payload)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if err := s.HandleWebhook(context.Background(), "push", "id", sig, payload); err != ErrZaloUnavailable {
		t.Fatalf("got %v, want ErrZaloUnavailable", err)
	}
}

func TestStartRestoresCredentialsButPublicConfigRedactsThem(t *testing.T) {
	z := &fakeZalo{sent: make(chan string, 1)}
	cfg := &domain.BotConfig{ZaloCredentials: json.RawMessage(`{"imei":"saved"}`)}
	s := New(z, fakeFormatter{}, &fakeCodec{}, cfg)
	defer s.Close()
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if string(z.loginCredentials) != string(cfg.ZaloCredentials) {
		t.Fatalf("credentials not restored: %s", z.loginCredentials)
	}
	if got := s.Config(); len(got.ZaloCredentials) != 0 {
		t.Fatal("public config leaked credentials")
	}
}

func TestCompleteSetupAutomaticallyAllowsAllRepositoriesBranchesAndEvents(t *testing.T) {
	z := &fakeZalo{sent: make(chan string, 1)}
	codec := &fakeCodec{}
	s := New(z, fakeFormatter{}, codec, nil)
	defer s.Close()
	result, err := s.CompleteSetup(context.Background(), SetupInput{GroupID: "group-1"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Bundle != "bundle" || result.WebhookSecret == "" {
		t.Fatalf("unexpected setup result: %#v", result)
	}
	if codec.encoded.Version != 2 || codec.encoded.Repository != "" || len(codec.encoded.Branches) != 0 {
		t.Fatalf("unexpected auto config: %#v", codec.encoded)
	}
	if len(codec.encoded.Events) != 1 || codec.encoded.Events[0] != "*" {
		t.Fatalf("events should allow all: %#v", codec.encoded.Events)
	}
}
