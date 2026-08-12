package httpui

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/HOANGQUANGMINH371195/Github-Zalo-Bot/internal/application"
)

//go:embed web/*
var webFiles embed.FS

type Server struct {
	app      *application.Service
	password string
	session  string
	limiter  *loginLimiter
}

func New(app *application.Service, password string) http.Handler {
	s := &Server{app: app, password: password, session: randomSession(), limiter: newLoginLimiter()}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.health)
	mux.HandleFunc("GET /ready", s.ready)
	mux.HandleFunc("POST /webhooks/github", s.webhook)
	mux.HandleFunc("GET /", s.index)
	mux.HandleFunc("GET /assets/", s.asset)
	mux.HandleFunc("POST /api/auth/login", s.login)
	mux.Handle("GET /api/setup/status", s.auth(http.HandlerFunc(s.status)))
	mux.Handle("GET /api/setup/config", s.auth(http.HandlerFunc(s.config)))
	mux.Handle("POST /api/setup/qr", s.auth(http.HandlerFunc(s.startQR)))
	mux.Handle("GET /api/setup/groups", s.auth(http.HandlerFunc(s.groups)))
	mux.Handle("POST /api/setup/complete", s.auth(http.HandlerFunc(s.complete)))
	return securityHeaders(mux)
}

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		cookie, err := r.Cookie("gzb_setup")
		if err != nil || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(s.session)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Cần đăng nhập bằng SETUP_PASSWORD"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	clientIP := requestIP(r)
	if !s.limiter.allow(clientIP) {
		w.Header().Set("Retry-After", "60")
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "Quá nhiều lần đăng nhập thất bại; hãy thử lại sau"})
		return
	}
	var input struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &input); err != nil || subtle.ConstantTimeCompare([]byte(input.Password), []byte(s.password)) != 1 {
		s.limiter.failure(clientIP)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Mật khẩu không đúng"})
		return
	}
	s.limiter.success(clientIP)
	http.SetCookie(w, &http.Cookie{Name: "gzb_setup", Value: s.session, Path: "/", MaxAge: 12 * 60 * 60, HttpOnly: true, Secure: requestHTTPS(r), SameSite: http.SameSiteStrictMode})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func randomSession() string {
	value := make([]byte, 32)
	if _, err := rand.Read(value); err != nil {
		panic("cannot generate setup session")
	}
	return hex.EncodeToString(value)
}

func requestHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func (s *Server) asset(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/assets/")
	if name != "style.css" && name != "app.js" {
		http.NotFound(w, r)
		return
	}
	data, err := webFiles.ReadFile("web/" + name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if name == "style.css" {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	} else {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	}
	_, _ = w.Write(data)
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
	err = s.app.HandleWebhook(r.Context(), r.Header.Get("X-GitHub-Event"), r.Header.Get("X-GitHub-Delivery"), r.Header.Get("X-Hub-Signature-256"), body)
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
	case errors.Is(err, application.ErrZaloUnavailable):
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
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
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
		w.Header().Set("Content-Security-Policy", strings.Join([]string{"default-src 'self'", "base-uri 'none'", "frame-ancestors 'none'", "form-action 'self'", "img-src 'self' data:", "style-src 'self'", "script-src 'self'"}, "; "))
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		next.ServeHTTP(w, r)
	})
}

type loginAttempt struct {
	failures     int
	windowStart  time.Time
	blockedUntil time.Time
}
type loginLimiter struct {
	mu       sync.Mutex
	attempts map[string]loginAttempt
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{attempts: make(map[string]loginAttempt)}
}
func (l *loginLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return time.Now().After(l.attempts[key].blockedUntil)
}
func (l *loginLimiter) failure(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if len(l.attempts) >= 1000 {
		for candidate, attempt := range l.attempts {
			if now.After(attempt.blockedUntil) && now.Sub(attempt.windowStart) > 5*time.Minute {
				delete(l.attempts, candidate)
			}
		}
		if len(l.attempts) >= 1000 {
			key = "__overflow__"
		}
	}
	a := l.attempts[key]
	if now.Sub(a.windowStart) > 5*time.Minute {
		a = loginAttempt{windowStart: now}
	}
	if a.windowStart.IsZero() {
		a.windowStart = now
	}
	a.failures++
	if a.failures >= 10 {
		a.blockedUntil = now.Add(15 * time.Minute)
	}
	l.attempts[key] = a
}
func (l *loginLimiter) success(key string) {
	l.mu.Lock()
	delete(l.attempts, key)
	l.mu.Unlock()
}
func requestIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

func HTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 45 * time.Second, IdleTimeout: 60 * time.Second}
}
