package application

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/HOANGQUANGMINH371195/Github-Zalo-Bot/internal/domain"
)

var repositoryPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

type BundleCodec interface {
	Encode(domain.BotConfig) (string, error)
}

type SetupInput struct {
	Repository string   `json:"repository"`
	Branches   []string `json:"branches"`
	Events     []string `json:"events"`
	GroupID    string   `json:"groupId"`
}

type SetupResult struct {
	Bundle        string `json:"bundle"`
	WebhookSecret string `json:"webhookSecret"`
}

type Service struct {
	zalo      domain.ZaloGateway
	formatter domain.EventFormatter
	codec     BundleCodec

	mu         sync.RWMutex
	config     *domain.BotConfig
	queue      chan queuedNotification
	deliveries sync.Map
	stop       chan struct{}
	wg         sync.WaitGroup
}

type queuedNotification struct{ deliveryID, groupID, message string }

func New(zalo domain.ZaloGateway, formatter domain.EventFormatter, codec BundleCodec, config *domain.BotConfig) *Service {
	s := &Service{zalo: zalo, formatter: formatter, codec: codec, config: config, queue: make(chan queuedNotification, 128), stop: make(chan struct{})}
	s.wg.Add(1)
	go s.worker()
	return s
}

func (s *Service) Start(ctx context.Context) error {
	cfg := s.configSnapshot(false)
	if cfg == nil || len(cfg.ZaloCredentials) == 0 {
		return nil
	}
	return s.zalo.LoginWithCredentials(ctx, cfg.ZaloCredentials)
}

func (s *Service) Close() {
	close(s.stop)
	s.wg.Wait()
	_ = s.zalo.Close()
}

func (s *Service) Config() *domain.BotConfig {
	return s.configSnapshot(true)
}

func (s *Service) configSnapshot(redactCredentials bool) *domain.BotConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.config == nil {
		return nil
	}
	copy := *s.config
	copy.Branches = append([]string(nil), s.config.Branches...)
	copy.Events = append([]string(nil), s.config.Events...)
	copy.ZaloCredentials = append(json.RawMessage(nil), s.config.ZaloCredentials...)
	if redactCredentials {
		copy.ZaloCredentials = nil
	}
	return &copy
}

func (s *Service) Ready(ctx context.Context) bool {
	if s.Config() == nil {
		return false
	}
	status, err := s.zalo.LoginStatus(ctx)
	return err == nil && status.Status == "connected"
}

func (s *Service) StartQRLogin(ctx context.Context) error { return s.zalo.StartQRLogin(ctx) }
func (s *Service) LoginStatus(ctx context.Context) (domain.LoginStatus, error) {
	return s.zalo.LoginStatus(ctx)
}
func (s *Service) Groups(ctx context.Context) ([]domain.Group, error) { return s.zalo.Groups(ctx) }

func (s *Service) CompleteSetup(ctx context.Context, input SetupInput) (SetupResult, error) {
	input.Repository = strings.TrimSpace(input.Repository)
	input.GroupID = strings.TrimSpace(input.GroupID)
	if !repositoryPattern.MatchString(input.Repository) {
		return SetupResult{}, errors.New("repository phải có dạng owner/name")
	}
	if input.GroupID == "" {
		return SetupResult{}, errors.New("hãy chọn nhóm Zalo")
	}
	if len(input.GroupID) > 128 || len(input.Branches) > 100 || len(input.Events) > 100 {
		return SetupResult{}, errors.New("cấu hình vượt quá giới hạn cho phép")
	}
	for _, value := range append(append([]string(nil), input.Branches...), input.Events...) {
		if len(value) > 200 {
			return SetupResult{}, errors.New("tên branch hoặc event quá dài")
		}
	}
	if len(input.Events) == 0 {
		input.Events = []string{"push", "pull_request", "workflow_run"}
	}
	credentials, err := s.zalo.ExportCredentials(ctx)
	if err != nil {
		return SetupResult{}, fmt.Errorf("lấy phiên Zalo: %w", err)
	}
	secret := ""
	s.mu.RLock()
	if s.config != nil {
		secret = s.config.WebhookSecret
	}
	s.mu.RUnlock()
	if secret == "" {
		secret, err = randomSecret()
		if err != nil {
			return SetupResult{}, err
		}
	}
	cfg := domain.BotConfig{
		Version: 1, Repository: input.Repository, Branches: cleanList(input.Branches), Events: cleanList(input.Events),
		GroupID: input.GroupID, WebhookSecret: secret, ZaloCredentials: json.RawMessage(credentials),
	}
	bundle, err := s.codec.Encode(cfg)
	if err != nil {
		return SetupResult{}, err
	}
	s.mu.Lock()
	s.config = &cfg
	s.mu.Unlock()
	return SetupResult{Bundle: bundle, WebhookSecret: secret}, nil
}

func (s *Service) HandleWebhook(ctx context.Context, event, deliveryID, signature string, payload []byte) error {
	s.mu.RLock()
	if s.config == nil {
		s.mu.RUnlock()
		return ErrNotConfigured
	}
	cfg := *s.config
	s.mu.RUnlock()
	if !validSignature(payload, signature, cfg.WebhookSecret) {
		return ErrInvalidSignature
	}
	status, err := s.zalo.LoginStatus(ctx)
	if err != nil || status.Status != "connected" {
		return ErrZaloUnavailable
	}
	n, err := s.formatter.Format(event, payload)
	if err != nil {
		return err
	}
	if !strings.EqualFold(n.Repository, cfg.Repository) {
		return ErrRepositoryNotAllowed
	}
	if n.Message == "" || !eventAllowed(cfg.Events, event) || !allowed(cfg.Branches, n.Branch) {
		return nil
	}
	if deliveryID != "" {
		if _, loaded := s.deliveries.LoadOrStore(deliveryID, time.Now()); loaded {
			return nil
		}
	}
	item := queuedNotification{deliveryID: deliveryID, groupID: cfg.GroupID, message: truncate(n.Message, 4000)}
	select {
	case s.queue <- item:
		if deliveryID != "" {
			time.AfterFunc(time.Hour, func() { s.deliveries.Delete(deliveryID) })
		}
		return nil
	default:
		// Cho phép GitHub Action thử lại cùng delivery sau khi hàng đợi bớt đầy.
		if deliveryID != "" {
			s.deliveries.Delete(deliveryID)
		}
		return ErrQueueFull
	}
}

var (
	ErrNotConfigured        = errors.New("bot chưa được cấu hình")
	ErrInvalidSignature     = errors.New("chữ ký webhook không hợp lệ")
	ErrRepositoryNotAllowed = errors.New("repository không được phép")
	ErrQueueFull            = errors.New("hàng đợi thông báo đang đầy")
	ErrZaloUnavailable      = errors.New("phiên Zalo chưa sẵn sàng")
)

func (s *Service) worker() {
	defer s.wg.Done()
	for {
		select {
		case <-s.stop:
			return
		case item := <-s.queue:
			var err error
			for attempt := 1; attempt <= 3; attempt++ {
				ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
				err = s.zalo.SendGroupMessage(ctx, item.groupID, item.message)
				cancel()
				if err == nil {
					break
				}
				time.Sleep(time.Duration(attempt) * time.Second)
			}
			if err != nil {
				log.Printf("delivery %s: gửi Zalo thất bại: %v", item.deliveryID, err)
			}
		}
	}
}

func validSignature(body []byte, header, secret string) bool {
	if secret == "" || !strings.HasPrefix(header, "sha256=") {
		return false
	}
	provided, err := hex.DecodeString(strings.TrimPrefix(header, "sha256="))
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return hmac.Equal(provided, mac.Sum(nil))
}

func randomSecret() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
func cleanList(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}
func allowed(values []string, value string) bool {
	if len(values) == 0 || value == "" {
		return true
	}
	for _, v := range values {
		if v == "*" || v == value {
			return true
		}
	}
	return false
}
func eventAllowed(values []string, event string) bool {
	if allowed(values, event) {
		return true
	}
	for _, configured := range values {
		if configured == "pull_request" && strings.HasPrefix(event, "pull_request_") {
			return true
		}
		if configured == "workflow_run" && event == "workflow_job" {
			return true
		}
	}
	return false
}
func truncate(value string, max int) string {
	r := []rune(value)
	if len(r) <= max {
		return value
	}
	return string(r[:max-1]) + "…"
}
