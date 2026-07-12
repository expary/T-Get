package telegram

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gotd/td/bin"
	gotdtelegram "github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
)

func TestRestoreWithoutSessionDoesNotStartAuthentication(t *testing.T) {
	lifecycle, cancel := context.WithCancel(context.Background())
	defer cancel()
	sessionPath := filepath.Join(t.TempDir(), "telegram.session")
	manager := NewManager(lifecycle, sessionPath)
	if err := manager.Restore(t.Context(), Config{
		APIID:   12345,
		APIHash: "0123456789abcdef0123456789abcdef",
		Phone:   "+8613800000000",
	}); err != nil {
		t.Fatalf("restore without session: %v", err)
	}
	status := manager.Status()
	if status.Status != AuthLoggedOut || status.Phone != "+8613800000000" {
		t.Fatalf("unexpected status: %+v", status)
	}
	if err := manager.SubmitCode(t.Context(), "12345"); !errors.Is(err, ErrCodeNotExpected) {
		t.Fatalf("SubmitCode() error = %v, want ErrCodeNotExpected", err)
	}
}

func TestNormalizeConfigPhoneRequirement(t *testing.T) {
	cfg := Config{APIID: 12345, APIHash: "0123456789abcdef0123456789abcdef"}
	if _, err := normalizeConfig(cfg, false); err != nil {
		t.Fatalf("QR/restore config without phone: %v", err)
	}
	if _, err := normalizeConfig(cfg, true); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("phone config error = %v, want ErrNotConfigured", err)
	}
	cfg.Phone = "13800000000"
	if _, err := normalizeConfig(cfg, false); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("optional malformed phone error = %v, want ErrNotConfigured", err)
	}
}

func TestQRStatusFieldsAreScopedToQRState(t *testing.T) {
	manager := NewManager(context.Background(), filepath.Join(t.TempDir(), "telegram.session"))
	manager.mu.Lock()
	manager.generation = 1
	manager.mu.Unlock()
	expiresAt := time.Date(2026, time.July, 11, 12, 30, 0, 0, time.UTC)
	manager.setQRState(1, "tg://login?token=test", expiresAt)

	status := manager.Status()
	if status.Status != AuthQRRequired || status.QRURL != "tg://login?token=test" || status.QRExpiresAt != expiresAt.Format(time.RFC3339) {
		t.Fatalf("unexpected QR status: %+v", status)
	}
	manager.setState(1, AuthPasswordRequired, "", nil)
	status = manager.Status()
	if status.QRURL != "" || status.QRExpiresAt != "" {
		t.Fatalf("QR fields leaked into password state: %+v", status)
	}
	payload, err := json.Marshal(status)
	if err != nil {
		t.Fatalf("marshal password status: %v", err)
	}
	if strings.Contains(string(payload), "qrUrl") || strings.Contains(string(payload), "qrExpiresAt") {
		t.Fatalf("QR fields were not omitted: %s", payload)
	}
}

func TestConcurrentPasswordSubmissionsDoNotBlock(t *testing.T) {
	manager := NewManager(context.Background(), filepath.Join(t.TempDir(), "telegram.session"))
	attempt := &authAttempt{code: make(chan string), password: make(chan string)}
	manager.mu.Lock()
	manager.generation = 1
	manager.state = AuthPasswordRequired
	manager.attempt = attempt
	manager.mu.Unlock()

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	results := make(chan error, 2)
	go func() { results <- manager.SubmitPassword(ctx, "first-password") }()
	go func() { results <- manager.SubmitPassword(ctx, "second-password") }()

	select {
	case <-attempt.password:
		manager.setState(1, AuthAuthenticated, "Test User", nil)
	case <-ctx.Done():
		t.Fatal("no password submission reached the active attempt")
	}

	var succeeded, rejected int
	for range 2 {
		select {
		case err := <-results:
			switch {
			case err == nil:
				succeeded++
			case errors.Is(err, ErrPasswordNotExpected):
				rejected++
			default:
				t.Fatalf("unexpected submission error: %v", err)
			}
		case <-ctx.Done():
			t.Fatal("concurrent password submission blocked")
		}
	}
	if succeeded != 1 || rejected != 1 {
		t.Fatalf("submission results: succeeded=%d rejected=%d", succeeded, rejected)
	}
}

func TestLogoutRevokesAndRemovesSession(t *testing.T) {
	sessionPath := filepath.Join(t.TempDir(), "telegram.session")
	if err := os.WriteFile(sessionPath, []byte("session"), 0o600); err != nil {
		t.Fatalf("write session: %v", err)
	}
	invocations := 0
	manager := NewManager(context.Background(), sessionPath)
	manager.mu.Lock()
	manager.state = AuthAuthenticated
	manager.phone = "+8613800000000"
	manager.displayName = "Test User"
	manager.api = tg.NewClient(gotdtelegram.InvokeFunc(func(_ context.Context, input bin.Encoder, _ bin.Decoder) error {
		if _, ok := input.(*tg.AuthLogOutRequest); !ok {
			t.Fatalf("unexpected request type %T", input)
		}
		invocations++
		return nil
	}))
	manager.mu.Unlock()

	if err := manager.Logout(t.Context()); err != nil {
		t.Fatalf("logout: %v", err)
	}
	if err := manager.Logout(t.Context()); err != nil {
		t.Fatalf("idempotent logout: %v", err)
	}
	if invocations != 1 {
		t.Fatalf("logout RPC invocations = %d, want 1", invocations)
	}
	if _, err := os.Stat(sessionPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("session still exists: %v", err)
	}
	status := manager.Status()
	if status.Status != AuthLoggedOut || status.DisplayName != "" || status.Phone != "+8613800000000" {
		t.Fatalf("unexpected logout status: %+v", status)
	}
}

func TestLogoutKeepsSessionWhenRemoteLogoutFails(t *testing.T) {
	sessionPath := filepath.Join(t.TempDir(), "telegram.session")
	if err := os.WriteFile(sessionPath, []byte("session"), 0o600); err != nil {
		t.Fatalf("write session: %v", err)
	}
	manager := NewManager(context.Background(), sessionPath)
	manager.mu.Lock()
	manager.state = AuthAuthenticated
	manager.api = tg.NewClient(gotdtelegram.InvokeFunc(func(context.Context, bin.Encoder, bin.Decoder) error {
		return errors.New("network unavailable")
	}))
	manager.mu.Unlock()

	if err := manager.Logout(t.Context()); !errors.Is(err, ErrTelegram) {
		t.Fatalf("Logout() error = %v, want ErrTelegram", err)
	}
	if _, err := os.Stat(sessionPath); err != nil {
		t.Fatalf("session was removed after failed remote logout: %v", err)
	}
	if manager.Status().Status != AuthAuthenticated {
		t.Fatalf("state changed after failed remote logout: %+v", manager.Status())
	}
}

func TestResolverForProxyValidatesScheme(t *testing.T) {
	for _, raw := range []string{"", "socks5://127.0.0.1:1080", "http://127.0.0.1:8080", "https://proxy.example:443"} {
		if _, err := resolverForProxy(raw); err != nil {
			t.Fatalf("resolverForProxy(%q): %v", raw, err)
		}
	}
	if _, err := resolverForProxy("ftp://127.0.0.1"); err == nil {
		t.Fatal("unsupported proxy scheme was accepted")
	}
	if _, err := resolverForProxy("socks5://user:secret@127.0.0.1:1080"); err == nil {
		t.Fatal("proxy credentials were accepted")
	}
}

func TestSafeFilename(t *testing.T) {
	if got := safeFilename("../../video.mp4"); got != "video.mp4" {
		t.Fatalf("safeFilename traversal = %q", got)
	}
	if got := safeFilename("..\\..\\clip.mp4"); got != "clip.mp4" {
		t.Fatalf("safeFilename Windows traversal = %q", got)
	}
	longName := safeFilename(strings.Repeat("视频", 100) + ".mp4")
	if len(longName) > 180 || !strings.HasSuffix(longName, ".mp4") {
		t.Fatalf("safeFilename long name = %q (%d bytes)", longName, len(longName))
	}
}

func TestHTTPConnectProxyPreservesBufferedTunnelData(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { listener.Close() })
	serverErr := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			serverErr <- err
			return
		}
		defer conn.Close()
		request, err := http.ReadRequest(bufio.NewReader(conn))
		if err != nil {
			serverErr <- err
			return
		}
		if request.Method != http.MethodConnect {
			serverErr <- fmt.Errorf("method = %s", request.Method)
			return
		}
		_, err = io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\nhello")
		serverErr <- err
	}()

	proxyURL, err := url.Parse("http://" + listener.Addr().String())
	if err != nil {
		t.Fatalf("parse proxy URL: %v", err)
	}
	conn, err := (&connectProxyDialer{url: proxyURL}).DialContext(t.Context(), "tcp", "telegram.example:443")
	if err != nil {
		t.Fatalf("dial through proxy: %v", err)
	}
	defer conn.Close()
	payload := make([]byte, 5)
	if _, err := io.ReadFull(conn, payload); err != nil {
		t.Fatalf("read tunneled payload: %v", err)
	}
	if string(payload) != "hello" {
		t.Fatalf("payload = %q", payload)
	}
	if err := <-serverErr; err != nil {
		t.Fatalf("proxy server: %v", err)
	}
}
