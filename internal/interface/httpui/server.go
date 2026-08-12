package httpui

import (
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/HOANGQUANGMINH371195/Github-Zalo-Bot/internal/application"
)

//go:embed web/*
var webFiles embed.FS

type Server struct {
	app      *application.Service
	password string
}

func New(app *application.Service, password string) http.Handler {
	s := &Server{app: app, password: password}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.health)
	mux.HandleFunc("GET /ready", s.ready)
	mux.HandleFunc("POST /webhooks/github", s.webhook)
	mux.Handle("GET /", s.auth(http.HandlerFunc(s.index)))
	mux.Handle("GET /api/setup/status", s.auth(http.HandlerFunc(s.status)))
	mux.Handle("GET /api/setup/config", s.auth(http.HandlerFunc(s.config)))
	mux.Handle("POST /api/setup/qr", s.auth(http.HandlerFunc(s.startQR)))
	mux.Handle("GET /api/setup/groups", s.auth(http.HandlerFunc(s.groups)))
	mux.Handle("POST /api/setup/complete", s.auth(http.HandlerFunc(s.complete)))
	return securityHeaders(mux)
}

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, password, ok := r.BasicAuth()
		if !ok || subtle.ConstantTimeCompare([]byte(password), []byte(s.password)) != 1 {
			w.Header().Set("WWW-Authenticate", `Basic realm="GitHub Zalo Bot setup", charset="UTF-8"`)
			http.Error(w, "Cần đăng nhập bằng mật khẩu SETUP_PASSWORD", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) index(w http.ResponseWriter, _ *http.Request) {
	data, err := webFiles.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, "UI unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(data)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	if !s.app.Ready(r.Context()) {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "setup_required"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}
func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	value, err := s.app.LoginStatus(r.Context())
	respond(w, value, err)
}
func (s *Server) config(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.app.Config())
}
func (s *Server) startQR(w http.ResponseWriter, r *http.Request) {
	err := s.app.StartQRLogin(r.Context())
	respond(w, map[string]bool{"started": err == nil}, err)
}
func (s *Server) groups(w http.ResponseWriter, r *http.Request) {
	value, err := s.app.Groups(r.Context())
	respond(w, value, err)
}
func (s *Server) complete(w http.ResponseWriter, r *http.Request) {
	var input application.SetupInput
	if err := decodeJSON(w, r, &input); err != nil {
		respond(w, nil, err)
		return
	}
	value, err := s.app.CompleteSetup(r.Context(), input)
	respond(w, value, err)
}

func (s *Server) webhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
	if err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	err = s.app.HandleWebhook(r.Header.Get("X-GitHub-Event"), r.Header.Get("X-GitHub-Delivery"), r.Header.Get("X-Hub-Signature-256"), body)
	if err == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	switch {
	case errors.Is(err, application.ErrInvalidSignature):
		http.Error(w, err.Error(), http.StatusUnauthorized)
	case errors.Is(err, application.ErrRepositoryNotAllowed):
		http.Error(w, err.Error(), http.StatusForbidden)
	case errors.Is(err, application.ErrNotConfigured):
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
	case errors.Is(err, application.ErrQueueFull):
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
	default:
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, output any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(output); err != nil {
		return errors.New("dữ liệu gửi lên không hợp lệ")
	}
	return nil
}
func respond(w http.ResponseWriter, value any, err error) {
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, value)
}
func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", strings.Join([]string{"default-src 'self'", "img-src 'self' data:", "style-src 'self' 'unsafe-inline'", "script-src 'self' 'unsafe-inline'"}, "; "))
		next.ServeHTTP(w, r)
	})
}

func HTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 45 * time.Second, IdleTimeout: 60 * time.Second}
}
