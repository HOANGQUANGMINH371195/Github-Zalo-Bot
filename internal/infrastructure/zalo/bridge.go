package zalo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/HOANGQUANGMINH371195/Github-Zalo-Bot/internal/domain"
)

type Bridge struct {
	baseURL string
	client  *http.Client
	cmd     *exec.Cmd
	cancel  context.CancelFunc
	mu      sync.Mutex
}

func Start(ctx context.Context, script string, port int) (*Bridge, error) {
	if script == "" {
		script = "bridge/server.mjs"
	}
	if port == 0 {
		port = 39001
	}
	processCtx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(processCtx, "node", script)
	cmd.Env = append(os.Environ(), "ZALO_BRIDGE_PORT="+strconv.Itoa(port))
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("start zca-js bridge: %w", err)
	}
	b := &Bridge{
		baseURL: fmt.Sprintf("http://127.0.0.1:%d", port),
		client:  &http.Client{Timeout: 35 * time.Second}, cmd: cmd, cancel: cancel,
	}
	go func() {
		if err := cmd.Wait(); err != nil && processCtx.Err() == nil {
			log.Printf("zca-js bridge stopped: %v", err)
		}
	}()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		requestCtx, stop := context.WithTimeout(ctx, time.Second)
		err := b.request(requestCtx, http.MethodGet, "/health", nil, nil)
		stop()
		if err == nil {
			return b, nil
		}
		time.Sleep(150 * time.Millisecond)
	}
	_ = b.Close()
	return nil, errors.New("zca-js bridge không khởi động trong 15 giây")
}

func (b *Bridge) StartQRLogin(ctx context.Context) error {
	return b.request(ctx, http.MethodPost, "/login/qr", struct{}{}, nil)
}

func (b *Bridge) LoginStatus(ctx context.Context) (domain.LoginStatus, error) {
	var result domain.LoginStatus
	err := b.request(ctx, http.MethodGet, "/status", nil, &result)
	return result, err
}

func (b *Bridge) LoginWithCredentials(ctx context.Context, credentials json.RawMessage) error {
	return b.request(ctx, http.MethodPost, "/login/credentials", map[string]json.RawMessage{"credentials": credentials}, nil)
}

func (b *Bridge) ExportCredentials(ctx context.Context) (json.RawMessage, error) {
	var result json.RawMessage
	err := b.request(ctx, http.MethodGet, "/credentials", nil, &result)
	return result, err
}

func (b *Bridge) Groups(ctx context.Context) ([]domain.Group, error) {
	var result []domain.Group
	err := b.request(ctx, http.MethodGet, "/groups", nil, &result)
	return result, err
}

func (b *Bridge) SendGroupMessage(ctx context.Context, groupID, message string) error {
	return b.request(ctx, http.MethodPost, "/messages", map[string]string{"groupId": groupID, "message": message}, nil)
}

func (b *Bridge) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.cancel == nil {
		return nil
	}
	b.cancel()
	b.cancel = nil
	return nil
}

func (b *Bridge) request(ctx context.Context, method, path string, input, output any) error {
	var body io.Reader
	if input != nil {
		data, err := json.Marshal(input)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, b.baseURL+path, body)
	if err != nil {
		return err
	}
	if input != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := b.client.Do(req)
	if err != nil {
		return fmt.Errorf("zca-js bridge: %w", err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		var apiErr struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(data, &apiErr)
		if apiErr.Error == "" {
			apiErr.Error = strings.TrimSpace(string(data))
		}
		return fmt.Errorf("zca-js bridge (%d): %s", res.StatusCode, apiErr.Error)
	}
	if output != nil && len(data) > 0 {
		if err := json.Unmarshal(data, output); err != nil {
			return fmt.Errorf("decode zca-js response: %w", err)
		}
	}
	return nil
}

var _ domain.ZaloGateway = (*Bridge)(nil)
