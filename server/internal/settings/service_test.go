package settings

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"t-get/server/internal/database"
)

func TestServiceStoresAndRedactsTelegramSettings(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	defaultDir := filepath.Join(t.TempDir(), "downloads")
	service := New(db, defaultDir)

	initial, err := service.Get(t.Context())
	if err != nil {
		t.Fatalf("get defaults: %v", err)
	}
	if initial.DownloadDir != defaultDir || initial.DownloadConcurrency != DefaultDownloadConcurrency || initial.DownloadSpeedLimit != 0 || initial.APIID != nil || initial.HasAPIHash || initial.APIHash != "" {
		t.Fatalf("unexpected defaults: %+v", initial)
	}
	apiID := 12345
	saved, err := service.Update(t.Context(), UpdateInput{
		DownloadDir:         filepath.Join(t.TempDir(), "saved-downloads"),
		ProxyURL:            "socks5://127.0.0.1:1080",
		DownloadConcurrency: 3,
		DownloadSpeedLimit:  2 << 20,
		APIID:               &apiID,
		APIHash:             "0123456789abcdef0123456789abcdef",
		Phone:               "+8613800000000",
	})
	if err != nil {
		t.Fatalf("save settings: %v", err)
	}
	if !saved.HasAPIHash || saved.APIHash != "" || saved.APIID == nil || *saved.APIID != apiID {
		t.Fatalf("sensitive setting was not redacted: %+v", saved)
	}

	updated, err := service.Update(t.Context(), UpdateInput{
		DownloadDir:         saved.DownloadDir,
		ProxyURL:            "",
		DownloadConcurrency: 2,
		DownloadSpeedLimit:  1 << 20,
		APIID:               &apiID,
		APIHash:             "",
		Phone:               "+8613900000000",
	})
	if err != nil {
		t.Fatalf("update without replacing hash: %v", err)
	}
	runtime, err := service.Runtime(t.Context())
	if err != nil {
		t.Fatalf("get runtime settings: %v", err)
	}
	if updated.APIHash != "" || runtime.APIHash != "0123456789abcdef0123456789abcdef" || runtime.Phone != "+8613900000000" || runtime.DownloadConcurrency != 2 || runtime.DownloadSpeedLimit != 1<<20 {
		t.Fatalf("unexpected updated runtime: view=%+v runtime=%+v", updated, runtime)
	}
}

func TestServiceUpdatesGeneralAndTelegramAPIIndependently(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	service := New(db, filepath.Join(t.TempDir(), "downloads"))

	const apiHash = "0123456789abcdef0123456789abcdef"
	apiID := 12345
	apiView, err := service.UpdateTelegramAPI(t.Context(), TelegramAPIInput{
		APIID:   &apiID,
		APIHash: apiHash,
	})
	if err != nil {
		t.Fatalf("save Telegram API without phone: %v", err)
	}
	if apiView.APIHash != "" || !apiView.HasAPIHash || apiView.Phone != "" {
		t.Fatalf("unexpected Telegram API view: %+v", apiView)
	}

	downloadDir := filepath.Join(t.TempDir(), "general-downloads ")
	generalView, err := service.UpdateGeneral(t.Context(), GeneralInput{
		DownloadDir:         downloadDir,
		ProxyURL:            "socks5://127.0.0.1:1080",
		DownloadConcurrency: 4,
		DownloadSpeedLimit:  4 << 20,
	})
	if err != nil {
		t.Fatalf("save general settings: %v", err)
	}
	if generalView.APIID == nil || *generalView.APIID != apiID || !generalView.HasAPIHash {
		t.Fatalf("general settings overwrote Telegram API settings: %+v", generalView)
	}

	newAPIID := 54321
	updatedView, err := service.UpdateTelegramAPI(t.Context(), TelegramAPIInput{APIID: &newAPIID})
	if err != nil {
		t.Fatalf("update Telegram API while preserving hash: %v", err)
	}
	runtime, err := service.Runtime(t.Context())
	if err != nil {
		t.Fatalf("get runtime settings: %v", err)
	}
	if updatedView.APIHash != "" || runtime.DownloadDir != downloadDir || runtime.ProxyURL != "socks5://127.0.0.1:1080" || runtime.DownloadConcurrency != 4 || runtime.DownloadSpeedLimit != 4<<20 {
		t.Fatalf("Telegram API settings overwrote general settings: view=%+v runtime=%+v", updatedView, runtime)
	}
	if runtime.APIID != newAPIID || runtime.APIHash != apiHash || runtime.Phone != "" {
		t.Fatalf("unexpected Telegram API runtime: %+v", runtime)
	}

	if err := service.UpdatePhone(t.Context(), "+8613800000000"); err != nil {
		t.Fatalf("update phone independently: %v", err)
	}
	runtime, err = service.Runtime(t.Context())
	if err != nil {
		t.Fatalf("get runtime settings after phone update: %v", err)
	}
	if runtime.Phone != "+8613800000000" || runtime.DownloadDir != downloadDir || runtime.ProxyURL != "socks5://127.0.0.1:1080" || runtime.APIID != newAPIID || runtime.APIHash != apiHash {
		t.Fatalf("phone update overwrote other settings: %+v", runtime)
	}
}

func TestServiceValidatesSensitiveSettings(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	service := New(db, filepath.Join(t.TempDir(), "downloads"))
	apiID := 1
	downloadDir := filepath.Join(t.TempDir(), "downloads")

	tests := []struct {
		name  string
		input UpdateInput
		want  error
	}{
		{name: "hash required", input: UpdateInput{DownloadDir: downloadDir, DownloadConcurrency: 1, APIID: &apiID, Phone: "+8613800000000"}, want: ErrInvalidAPIHash},
		{name: "proxy", input: UpdateInput{DownloadDir: downloadDir, ProxyURL: "ftp://localhost", DownloadConcurrency: 1, APIID: &apiID, APIHash: "0123456789abcdef0123456789abcdef", Phone: "+8613800000000"}, want: ErrInvalidProxy},
		{name: "proxy credentials", input: UpdateInput{DownloadDir: downloadDir, ProxyURL: "socks5://user:secret@localhost:1080", DownloadConcurrency: 1, APIID: &apiID, APIHash: "0123456789abcdef0123456789abcdef", Phone: "+8613800000000"}, want: ErrInvalidProxy},
		{name: "concurrency low", input: UpdateInput{DownloadDir: downloadDir, APIID: &apiID, APIHash: "0123456789abcdef0123456789abcdef", Phone: "+8613800000000"}, want: ErrInvalidConcurrency},
		{name: "concurrency high", input: UpdateInput{DownloadDir: downloadDir, DownloadConcurrency: MaxDownloadConcurrency + 1, APIID: &apiID, APIHash: "0123456789abcdef0123456789abcdef", Phone: "+8613800000000"}, want: ErrInvalidConcurrency},
		{name: "speed low", input: UpdateInput{DownloadDir: downloadDir, DownloadConcurrency: 1, DownloadSpeedLimit: -1, APIID: &apiID, APIHash: "0123456789abcdef0123456789abcdef", Phone: "+8613800000000"}, want: ErrInvalidSpeedLimit},
		{name: "speed high", input: UpdateInput{DownloadDir: downloadDir, DownloadConcurrency: 1, DownloadSpeedLimit: MaxDownloadSpeedLimit + 1, APIID: &apiID, APIHash: "0123456789abcdef0123456789abcdef", Phone: "+8613800000000"}, want: ErrInvalidSpeedLimit},
		{name: "phone", input: UpdateInput{DownloadDir: downloadDir, DownloadConcurrency: 1, APIID: &apiID, APIHash: "0123456789abcdef0123456789abcdef", Phone: "13800000000"}, want: ErrInvalidPhone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := service.Update(t.Context(), tt.input); !errors.Is(err, tt.want) {
				t.Fatalf("Update() error = %v, want %v", err, tt.want)
			}
		})
	}
	parentFile := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(parentFile, nil, 0o600); err != nil {
		t.Fatalf("create non-directory parent: %v", err)
	}
	if _, err := service.UpdateGeneral(t.Context(), GeneralInput{
		DownloadDir:         filepath.Join(parentFile, "child"),
		DownloadConcurrency: 1,
	}); !errors.Is(err, ErrInvalidDownloadDir) {
		t.Fatalf("non-directory parent error = %v, want ErrInvalidDownloadDir", err)
	}
}

func TestServiceListsDirectories(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"beta", "alpha", "trailing "} {
		if err := os.Mkdir(filepath.Join(root, name), 0o700); err != nil {
			t.Fatalf("create directory %s: %v", name, err)
		}
	}
	filePath := filepath.Join(root, "file.txt")
	if err := os.WriteFile(filePath, []byte("not a directory"), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	invalidName := string([]byte{0xff})
	if err := os.Mkdir(filepath.Join(root, invalidName), 0o700); err != nil {
		t.Logf("filesystem rejected non-UTF-8 directory fixture: %v", err)
	}
	service := New(nil, root)

	listing, err := service.ListDirectories(t.Context(), root)
	if err != nil {
		t.Fatalf("list directories: %v", err)
	}
	if listing.Path != root || listing.ParentPath != filepath.Dir(root) {
		t.Fatalf("unexpected listing paths: %+v", listing)
	}
	if len(listing.Directories) != 3 || listing.Directories[0].Name != "alpha" || listing.Directories[1].Name != "beta" || listing.Directories[2].Name != "trailing " {
		t.Fatalf("unexpected directories: %+v", listing.Directories)
	}
	if _, err := service.ListDirectories(t.Context(), "relative/path"); !errors.Is(err, ErrInvalidDownloadDir) {
		t.Fatalf("relative path error = %v, want ErrInvalidDownloadDir", err)
	}
	if _, err := service.ListDirectories(t.Context(), filePath); !errors.Is(err, ErrInvalidDownloadDir) {
		t.Fatalf("file path error = %v, want ErrInvalidDownloadDir", err)
	}
	if _, err := service.ListDirectories(t.Context(), filepath.Join(root, "missing")); !errors.Is(err, ErrDirectoryNotFound) {
		t.Fatalf("missing path error = %v, want ErrDirectoryNotFound", err)
	}
	if _, err := service.ListDirectories(t.Context(), filepath.Join(filePath, "child")); !errors.Is(err, ErrDirectoryNotFound) {
		t.Fatalf("not-directory component error = %v, want ErrDirectoryNotFound", err)
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := service.ListDirectories(canceled, root); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled context error = %v, want context.Canceled", err)
	}
}

func TestMapDirectoryError(t *testing.T) {
	tests := []struct {
		err  error
		want error
	}{
		{err: &os.PathError{Err: syscall.ENOTDIR}, want: ErrDirectoryNotFound},
		{err: &os.PathError{Err: syscall.ELOOP}, want: ErrInvalidDownloadDir},
		{err: &os.PathError{Err: syscall.ENAMETOOLONG}, want: ErrInvalidDownloadDir},
		{err: &os.PathError{Err: syscall.EACCES}, want: ErrDirectoryUnreadable},
	}
	for _, tt := range tests {
		if err := mapDirectoryError(tt.err, ErrDirectoryNotFound, "test"); !errors.Is(err, tt.want) {
			t.Fatalf("mapDirectoryError(%v) = %v, want %v", tt.err, err, tt.want)
		}
	}
}
