package telegram

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/gotd/td/session"
	gotdtelegram "github.com/gotd/td/telegram"
	gotdauth "github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/telegram/auth/qrlogin"
	"github.com/gotd/td/telegram/dcs"
	"github.com/gotd/td/telegram/peers"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

type AuthState string

const (
	AuthLoggedOut        AuthState = "logged_out"
	AuthCodeRequired     AuthState = "code_required"
	AuthQRRequired       AuthState = "qr_required"
	AuthPasswordRequired AuthState = "password_required"
	AuthAuthenticated    AuthState = "authenticated"
)

var (
	ErrNotConfigured       = errors.New("Telegram account is not configured")
	ErrUnauthorized        = errors.New("Telegram account is not authenticated")
	ErrCodeNotExpected     = errors.New("Telegram verification code is not expected")
	ErrPasswordNotExpected = errors.New("Telegram password is not expected")
	ErrInvalidCode         = errors.New("Telegram verification code is invalid or expired")
	ErrInvalidPassword     = errors.New("Telegram two-step password is invalid")
	ErrSessionCleanup      = errors.New("Telegram session cleanup failed")
	ErrTelegram            = errors.New("Telegram request failed")
)

type Config struct {
	APIID    int
	APIHash  string
	Phone    string
	ProxyURL string
}

type AuthStatus struct {
	Status      AuthState `json:"status"`
	Phone       string    `json:"phone"`
	DisplayName string    `json:"displayName,omitempty"`
	QRURL       string    `json:"qrUrl,omitempty"`
	QRExpiresAt string    `json:"qrExpiresAt,omitempty"`
}

type authAttempt struct {
	code     chan string
	password chan string
}

type Manager struct {
	lifecycle   context.Context
	sessionPath string

	operationMu sync.Mutex
	mu          sync.RWMutex
	state       AuthState
	phone       string
	displayName string
	qrURL       string
	qrExpiresAt time.Time
	generation  uint64
	changed     chan struct{}
	runCancel   context.CancelFunc
	runDone     chan struct{}
	runErr      error
	attempt     *authAttempt
	api         *tg.Client
	peers       *peers.Manager
}

func NewManager(lifecycle context.Context, sessionPath string) *Manager {
	if lifecycle == nil {
		lifecycle = context.Background()
	}
	return &Manager{
		lifecycle:   lifecycle,
		sessionPath: filepath.Clean(sessionPath),
		state:       AuthLoggedOut,
		changed:     make(chan struct{}),
	}
}

func (m *Manager) Status() AuthStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()
	status := AuthStatus{Status: m.state, Phone: m.phone, DisplayName: m.displayName}
	if m.state == AuthQRRequired {
		status.QRURL = m.qrURL
		status.QRExpiresAt = m.qrExpiresAt.Format(time.RFC3339)
	}
	return status
}

// Restore reconnects an existing session without triggering a new login code.
func (m *Manager) Restore(ctx context.Context, cfg Config) error {
	normalized, err := normalizeConfig(cfg, false)
	if err != nil {
		return err
	}
	if _, err := os.Stat(m.sessionPath); errors.Is(err, os.ErrNotExist) {
		m.mu.Lock()
		m.phone = normalized.Phone
		m.signalLocked()
		m.mu.Unlock()
		return nil
	} else if err != nil {
		return fmt.Errorf("read Telegram session: %w", err)
	}
	return m.start(ctx, normalized, false, false)
}

func (m *Manager) Start(ctx context.Context, cfg Config) error {
	normalized, err := normalizeConfig(cfg, true)
	if err != nil {
		return err
	}
	return m.start(ctx, normalized, true, false)
}

func (m *Manager) StartQR(ctx context.Context, cfg Config) error {
	normalized, err := normalizeConfig(cfg, false)
	if err != nil {
		return err
	}
	return m.start(ctx, normalized, true, true)
}

func (m *Manager) SubmitCode(ctx context.Context, code string) error {
	code = strings.TrimSpace(code)
	if len(code) < 3 || len(code) > 8 || !digitsOnly(code) {
		return ErrInvalidCode
	}
	return m.submit(ctx, AuthCodeRequired, func(attempt *authAttempt) chan string {
		return attempt.code
	}, code)
}

func (m *Manager) SubmitPassword(ctx context.Context, password string) error {
	if password == "" || len(password) > 256 {
		return ErrInvalidPassword
	}
	return m.submit(ctx, AuthPasswordRequired, func(attempt *authAttempt) chan string {
		return attempt.password
	}, password)
}

func (m *Manager) Logout(ctx context.Context) error {
	m.operationMu.Lock()
	defer m.operationMu.Unlock()

	m.mu.RLock()
	api := m.api
	authenticated := m.state == AuthAuthenticated && api != nil
	m.mu.RUnlock()
	if authenticated {
		if _, err := api.AuthLogOut(ctx); err != nil && !gotdauth.IsUnauthorized(err) {
			return normalizeTelegramError(err)
		}
	}

	// Complete local cleanup even if the HTTP client disconnects after remote logout.
	cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := m.stop(cleanupCtx); err != nil {
		return err
	}
	if err := os.Remove(m.sessionPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%w: %v", ErrSessionCleanup, err)
	}

	m.mu.Lock()
	m.state = AuthLoggedOut
	m.displayName = ""
	m.api = nil
	m.peers = nil
	m.attempt = nil
	m.runErr = nil
	m.clearQRLocked()
	m.signalLocked()
	m.mu.Unlock()
	return nil
}

func (m *Manager) Close(ctx context.Context) error {
	m.operationMu.Lock()
	defer m.operationMu.Unlock()
	return m.stop(ctx)
}

func (m *Manager) start(ctx context.Context, cfg Config, authenticate, qr bool) error {
	m.operationMu.Lock()
	if err := m.stop(ctx); err != nil {
		m.operationMu.Unlock()
		return err
	}
	if err := secureSessionPath(m.sessionPath); err != nil {
		m.operationMu.Unlock()
		return err
	}
	resolver, err := resolverForProxy(cfg.ProxyURL)
	if err != nil {
		m.operationMu.Unlock()
		return err
	}

	runCtx, cancel := context.WithCancel(m.lifecycle)
	ready := make(chan error, 1)
	done := make(chan struct{})
	m.mu.Lock()
	m.generation++
	generation := m.generation
	m.state = AuthLoggedOut
	m.phone = cfg.Phone
	m.displayName = ""
	m.clearQRLocked()
	m.runCancel = cancel
	m.runDone = done
	m.runErr = nil
	m.api = nil
	m.peers = nil
	m.attempt = nil
	m.signalLocked()
	m.mu.Unlock()

	go m.runClient(runCtx, generation, cfg, resolver, authenticate, qr, ready, done)
	m.operationMu.Unlock()
	select {
	case err := <-ready:
		return normalizeTelegramError(err)
	case <-ctx.Done():
		cancel()
		return ctx.Err()
	}
}

func (m *Manager) runClient(
	ctx context.Context,
	generation uint64,
	cfg Config,
	resolver dcs.Resolver,
	authenticate bool,
	qr bool,
	ready chan<- error,
	done chan<- struct{},
) {
	defer close(done)
	var readyOnce sync.Once
	notifyReady := func(err error) {
		readyOnce.Do(func() { ready <- err })
	}

	options := gotdtelegram.Options{
		Resolver:       resolver,
		SessionStorage: &session.FileStorage{Path: m.sessionPath},
		NoUpdates:      !qr,
		Device: gotdtelegram.DeviceConfig{
			DeviceModel:    "T-Get",
			AppVersion:     "0.1.0",
			SystemLangCode: "zh",
			LangCode:       "zh",
		},
	}
	var loggedIn qrlogin.LoggedIn
	if qr {
		dispatcher := tg.NewUpdateDispatcher()
		loggedIn = qrlogin.OnLoginToken(dispatcher)
		options.UpdateHandler = dispatcher
	}
	client := gotdtelegram.NewClient(cfg.APIID, cfg.APIHash, options)

	runErr := client.Run(ctx, func(runCtx context.Context) error {
		status, err := client.Auth().Status(runCtx)
		if err != nil {
			return err
		}
		if status.Authorized {
			if err := m.activate(runCtx, generation, client, status.User); err != nil {
				return err
			}
			notifyReady(nil)
			<-runCtx.Done()
			return nil
		}
		if !authenticate {
			m.setState(generation, AuthLoggedOut, "", nil)
			notifyReady(nil)
			return nil
		}

		attempt := &authAttempt{code: make(chan string), password: make(chan string)}
		m.mu.Lock()
		if generation == m.generation {
			m.attempt = attempt
			m.signalLocked()
		}
		m.mu.Unlock()
		if qr {
			authorization, err := client.QR().Auth(runCtx, loggedIn, func(_ context.Context, token qrlogin.Token) error {
				m.setQRState(generation, token.URL(), token.Expires())
				notifyReady(nil)
				return nil
			})
			if tgerr.Is(err, "SESSION_PASSWORD_NEEDED") {
				m.setState(generation, AuthPasswordRequired, "", nil)
				notifyReady(nil)
				select {
				case password := <-attempt.password:
					authorization, err = client.Auth().Password(runCtx, password)
				case <-runCtx.Done():
					return runCtx.Err()
				}
			}
			if err != nil {
				return err
			}
			user, ok := authorization.User.AsNotEmpty()
			if !ok {
				return ErrUnauthorized
			}
			if err := m.activate(runCtx, generation, client, user); err != nil {
				return err
			}
			notifyReady(nil)
			<-runCtx.Done()
			return nil
		}
		authenticator := interactiveAuthenticator{
			phone:   cfg.Phone,
			manager: m,
			attempt: attempt,
			ready:   notifyReady,
			gen:     generation,
		}
		if err := gotdauth.NewFlow(authenticator, gotdauth.SendCodeOptions{}).Run(runCtx, client.Auth()); err != nil {
			return err
		}
		status, err = client.Auth().Status(runCtx)
		if err != nil {
			return err
		}
		if !status.Authorized {
			return ErrUnauthorized
		}
		if err := m.activate(runCtx, generation, client, status.User); err != nil {
			return err
		}
		notifyReady(nil)
		<-runCtx.Done()
		return nil
	})

	readyErr := runErr
	if errors.Is(runErr, context.Canceled) && errors.Is(ctx.Err(), context.Canceled) {
		runErr = nil
	}
	notifyReady(readyErr)
	m.mu.Lock()
	if generation == m.generation {
		m.api = nil
		m.peers = nil
		m.attempt = nil
		m.clearQRLocked()
		m.runErr = normalizeTelegramError(runErr)
		if m.state != AuthLoggedOut {
			m.state = AuthLoggedOut
			m.displayName = ""
		}
		m.signalLocked()
	}
	m.mu.Unlock()
}

func (m *Manager) activate(ctx context.Context, generation uint64, client *gotdtelegram.Client, user *tg.User) error {
	peerManager := peers.Options{}.Build(client.API())
	if err := peerManager.Init(ctx); err != nil {
		return fmt.Errorf("initialize Telegram peers: %w", err)
	}
	displayName := displayName(user)
	m.mu.Lock()
	defer m.mu.Unlock()
	if generation != m.generation {
		return context.Canceled
	}
	m.api = client.API()
	m.peers = peerManager
	m.attempt = nil
	m.state = AuthAuthenticated
	m.displayName = displayName
	m.clearQRLocked()
	m.runErr = nil
	m.signalLocked()
	return nil
}

func (m *Manager) submit(
	ctx context.Context,
	expected AuthState,
	channel func(*authAttempt) chan string,
	value string,
) error {
	m.mu.RLock()
	if m.state != expected || m.attempt == nil {
		m.mu.RUnlock()
		if expected == AuthCodeRequired {
			return ErrCodeNotExpected
		}
		return ErrPasswordNotExpected
	}
	generation := m.generation
	target := channel(m.attempt)
	changed := m.changed
	m.mu.RUnlock()

	select {
	case target <- value:
	case <-changed:
		return unexpectedSubmissionError(expected)
	case <-ctx.Done():
		return ctx.Err()
	}
	for {
		select {
		case <-changed:
			m.mu.RLock()
			if generation != m.generation {
				m.mu.RUnlock()
				return unexpectedSubmissionError(expected)
			}
			state := m.state
			runErr := m.runErr
			changed = m.changed
			m.mu.RUnlock()
			if state != expected {
				if runErr != nil {
					return runErr
				}
				return nil
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func unexpectedSubmissionError(expected AuthState) error {
	if expected == AuthCodeRequired {
		return ErrCodeNotExpected
	}
	return ErrPasswordNotExpected
}

func (m *Manager) stop(ctx context.Context) error {
	m.mu.RLock()
	cancel, done := m.runCancel, m.runDone
	m.mu.RUnlock()
	if cancel == nil || done == nil {
		return nil
	}
	cancel()
	select {
	case <-done:
		m.mu.Lock()
		if m.runDone == done {
			m.runCancel = nil
			m.runDone = nil
		}
		m.mu.Unlock()
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *Manager) setState(generation uint64, state AuthState, displayName string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if generation != m.generation {
		return
	}
	m.state = state
	m.displayName = displayName
	m.clearQRLocked()
	m.runErr = normalizeTelegramError(err)
	m.signalLocked()
}

func (m *Manager) setQRState(generation uint64, url string, expiresAt time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if generation != m.generation {
		return
	}
	m.state = AuthQRRequired
	m.displayName = ""
	m.qrURL = url
	m.qrExpiresAt = expiresAt
	m.runErr = nil
	m.signalLocked()
}

func (m *Manager) clearQRLocked() {
	m.qrURL = ""
	m.qrExpiresAt = time.Time{}
}

func (m *Manager) signalLocked() {
	close(m.changed)
	m.changed = make(chan struct{})
}

func (m *Manager) client() (*tg.Client, *peers.Manager, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.state != AuthAuthenticated || m.api == nil || m.peers == nil {
		return nil, nil, ErrUnauthorized
	}
	return m.api, m.peers, nil
}

type interactiveAuthenticator struct {
	phone   string
	manager *Manager
	attempt *authAttempt
	ready   func(error)
	gen     uint64
}

func (a interactiveAuthenticator) Phone(context.Context) (string, error) {
	return a.phone, nil
}

func (a interactiveAuthenticator) Code(ctx context.Context, _ *tg.AuthSentCode) (string, error) {
	a.manager.setState(a.gen, AuthCodeRequired, "", nil)
	a.ready(nil)
	select {
	case code := <-a.attempt.code:
		return code, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func (a interactiveAuthenticator) Password(ctx context.Context) (string, error) {
	a.manager.setState(a.gen, AuthPasswordRequired, "", nil)
	select {
	case password := <-a.attempt.password:
		return password, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func (interactiveAuthenticator) AcceptTermsOfService(context.Context, tg.HelpTermsOfService) error {
	return errors.New("new Telegram account sign-up is not supported")
}

func (interactiveAuthenticator) SignUp(context.Context) (gotdauth.UserInfo, error) {
	return gotdauth.UserInfo{}, errors.New("new Telegram account sign-up is not supported")
}

func normalizeConfig(cfg Config, requirePhone bool) (Config, error) {
	cfg.APIHash = strings.TrimSpace(cfg.APIHash)
	cfg.Phone = strings.TrimSpace(cfg.Phone)
	cfg.ProxyURL = strings.TrimSpace(cfg.ProxyURL)
	if cfg.APIID <= 0 || cfg.APIHash == "" || len(cfg.APIHash) > 256 || len(cfg.Phone) > 32 {
		return Config{}, ErrNotConfigured
	}
	if requirePhone && cfg.Phone == "" {
		return Config{}, ErrNotConfigured
	}
	if cfg.Phone != "" && (!strings.HasPrefix(cfg.Phone, "+") || !digitsOnly(strings.TrimPrefix(cfg.Phone, "+"))) {
		return Config{}, ErrNotConfigured
	}
	return cfg, nil
}

func digitsOnly(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if !unicode.IsDigit(r) || r > unicode.MaxASCII {
			return false
		}
	}
	return true
}

func secureSessionPath(path string) error {
	if strings.TrimSpace(path) == "" || path == "." {
		return fmt.Errorf("Telegram session path is empty")
	}
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return fmt.Errorf("create Telegram session directory: %w", err)
	}
	if err := os.Chmod(directory, 0o700); err != nil {
		return fmt.Errorf("secure Telegram session directory: %w", err)
	}
	if _, err := os.Stat(path); err == nil {
		if err := os.Chmod(path, 0o600); err != nil {
			return fmt.Errorf("secure Telegram session file: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read Telegram session file: %w", err)
	}
	return nil
}

func displayName(user *tg.User) string {
	if user == nil {
		return ""
	}
	name := strings.TrimSpace(strings.TrimSpace(user.FirstName) + " " + strings.TrimSpace(user.LastName))
	if name != "" {
		return name
	}
	if user.Username != "" {
		return "@" + user.Username
	}
	return user.Phone
}

func normalizeTelegramError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	if tgerr.Is(err, tg.ErrPhoneCodeInvalid) || tgerr.Is(err, tg.ErrPhoneCodeExpired) || tgerr.Is(err, tg.ErrPhoneCodeEmpty) {
		return ErrInvalidCode
	}
	if tgerr.Is(err, tg.ErrPasswordHashInvalid) {
		return ErrInvalidPassword
	}
	if errors.Is(err, gotdauth.ErrPasswordInvalid) {
		return ErrInvalidPassword
	}
	if errors.Is(err, ErrUnauthorized) || errors.Is(err, ErrNotConfigured) {
		return err
	}
	return fmt.Errorf("%w: %v", ErrTelegram, err)
}
