package settings

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf8"
)

const (
	DefaultDownloadConcurrency = 1
	MaxDownloadConcurrency     = 8
	MaxDownloadSpeedLimit      = int64(1 << 30)

	keyDownloadDir         = "download_dir"
	keyProxyURL            = "proxy_url"
	keyDownloadConcurrency = "download_concurrency"
	keyDownloadSpeedLimit  = "download_speed_limit"
	keyAPIID               = "telegram_api_id"
	keyAPIHash             = "telegram_api_hash"
	keyPhone               = "telegram_phone"
)

var (
	ErrInvalidDownloadDir  = errors.New("invalid download directory")
	ErrInvalidProxy        = errors.New("invalid proxy URL")
	ErrInvalidConcurrency  = errors.New("invalid download concurrency")
	ErrInvalidSpeedLimit   = errors.New("invalid download speed limit")
	ErrInvalidAPIID        = errors.New("invalid Telegram API ID")
	ErrInvalidAPIHash      = errors.New("invalid Telegram API hash")
	ErrInvalidPhone        = errors.New("invalid Telegram phone number")
	ErrDirectoryNotFound   = errors.New("directory not found")
	ErrDirectoryUnreadable = errors.New("directory is not readable")
)

type View struct {
	DownloadDir         string `json:"downloadDir"`
	ProxyURL            string `json:"proxyUrl"`
	DownloadConcurrency int    `json:"downloadConcurrency"`
	DownloadSpeedLimit  int64  `json:"downloadSpeedLimit"`
	APIID               *int   `json:"apiId"`
	APIHash             string `json:"apiHash"`
	HasAPIHash          bool   `json:"hasApiHash"`
	Phone               string `json:"phone"`
}

type UpdateInput struct {
	DownloadDir         string `json:"downloadDir"`
	ProxyURL            string `json:"proxyUrl"`
	DownloadConcurrency int    `json:"downloadConcurrency"`
	DownloadSpeedLimit  int64  `json:"downloadSpeedLimit"`
	APIID               *int   `json:"apiId"`
	APIHash             string `json:"apiHash"`
	Phone               string `json:"phone"`
}

type GeneralInput struct {
	DownloadDir         string `json:"downloadDir"`
	ProxyURL            string `json:"proxyUrl"`
	DownloadConcurrency int    `json:"downloadConcurrency"`
	DownloadSpeedLimit  int64  `json:"downloadSpeedLimit"`
}

type TelegramAPIInput struct {
	APIID   *int   `json:"apiId"`
	APIHash string `json:"apiHash"`
}

type RuntimeConfig struct {
	DownloadDir         string
	ProxyURL            string
	DownloadConcurrency int
	DownloadSpeedLimit  int64
	APIID               int
	APIHash             string
	Phone               string
}

type DirectoryEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type DirectoryListing struct {
	Path        string           `json:"path"`
	ParentPath  string           `json:"parentPath"`
	Directories []DirectoryEntry `json:"directories"`
}

type Service struct {
	db                 *sql.DB
	defaultDownloadDir string
}

func New(db *sql.DB, defaultDownloadDir string) *Service {
	absolute, err := filepath.Abs(defaultDownloadDir)
	if err == nil {
		defaultDownloadDir = absolute
	}
	return &Service{db: db, defaultDownloadDir: filepath.Clean(defaultDownloadDir)}
}

func (s *Service) Get(ctx context.Context) (View, error) {
	runtime, err := s.Runtime(ctx)
	if err != nil {
		return View{}, err
	}
	var apiID *int
	if runtime.APIID > 0 {
		value := runtime.APIID
		apiID = &value
	}
	return View{
		DownloadDir:         runtime.DownloadDir,
		ProxyURL:            runtime.ProxyURL,
		DownloadConcurrency: runtime.DownloadConcurrency,
		DownloadSpeedLimit:  runtime.DownloadSpeedLimit,
		APIID:               apiID,
		APIHash:             "",
		HasAPIHash:          runtime.APIHash != "",
		Phone:               runtime.Phone,
	}, nil
}

func (s *Service) Runtime(ctx context.Context) (RuntimeConfig, error) {
	values, err := s.load(ctx)
	if err != nil {
		return RuntimeConfig{}, err
	}
	runtime := RuntimeConfig{
		DownloadDir:         values[keyDownloadDir],
		ProxyURL:            values[keyProxyURL],
		DownloadConcurrency: DefaultDownloadConcurrency,
		APIHash:             values[keyAPIHash],
		Phone:               values[keyPhone],
	}
	if runtime.DownloadDir == "" {
		runtime.DownloadDir = s.defaultDownloadDir
	}
	if raw := values[keyAPIID]; raw != "" {
		apiID, parseErr := strconv.Atoi(raw)
		if parseErr != nil || apiID <= 0 {
			return RuntimeConfig{}, fmt.Errorf("stored Telegram API ID is invalid")
		}
		runtime.APIID = apiID
	}
	if raw := values[keyDownloadConcurrency]; raw != "" {
		concurrency, parseErr := strconv.Atoi(raw)
		if parseErr != nil || concurrency < 1 || concurrency > MaxDownloadConcurrency {
			return RuntimeConfig{}, fmt.Errorf("stored download concurrency: %w", ErrInvalidConcurrency)
		}
		runtime.DownloadConcurrency = concurrency
	}
	if raw := values[keyDownloadSpeedLimit]; raw != "" {
		speedLimit, parseErr := strconv.ParseInt(raw, 10, 64)
		if parseErr != nil || speedLimit < 0 || speedLimit > MaxDownloadSpeedLimit {
			return RuntimeConfig{}, fmt.Errorf("stored download speed limit: %w", ErrInvalidSpeedLimit)
		}
		runtime.DownloadSpeedLimit = speedLimit
	}
	return runtime, nil
}

func (s *Service) Update(ctx context.Context, input UpdateInput) (View, error) {
	input.Phone = strings.TrimSpace(input.Phone)

	values, err := s.generalValues(GeneralInput{
		DownloadDir:         input.DownloadDir,
		ProxyURL:            input.ProxyURL,
		DownloadConcurrency: input.DownloadConcurrency,
		DownloadSpeedLimit:  input.DownloadSpeedLimit,
	})
	if err != nil {
		return View{}, err
	}
	telegramValues, err := s.telegramAPIValues(ctx, TelegramAPIInput{
		APIID:   input.APIID,
		APIHash: input.APIHash,
	})
	if err != nil {
		return View{}, err
	}
	if !validPhone(input.Phone) {
		return View{}, ErrInvalidPhone
	}
	for key, value := range telegramValues {
		values[key] = value
	}
	values[keyPhone] = input.Phone
	if err := s.upsert(ctx, values); err != nil {
		return View{}, err
	}
	return s.Get(ctx)
}

func (s *Service) UpdateGeneral(ctx context.Context, input GeneralInput) (View, error) {
	values, err := s.generalValues(input)
	if err != nil {
		return View{}, err
	}
	if err := s.upsert(ctx, values); err != nil {
		return View{}, err
	}
	return s.Get(ctx)
}

func (s *Service) UpdateTelegramAPI(ctx context.Context, input TelegramAPIInput) (View, error) {
	values, err := s.telegramAPIValues(ctx, input)
	if err != nil {
		return View{}, err
	}
	if err := s.upsert(ctx, values); err != nil {
		return View{}, err
	}
	return s.Get(ctx)
}

func (s *Service) UpdatePhone(ctx context.Context, phone string) error {
	phone = strings.TrimSpace(phone)
	if !validPhone(phone) {
		return ErrInvalidPhone
	}
	return s.upsert(ctx, map[string]string{keyPhone: phone})
}

func (s *Service) ListDirectories(ctx context.Context, value string) (DirectoryListing, error) {
	if !filepath.IsAbs(value) {
		return DirectoryListing{}, ErrInvalidDownloadDir
	}
	directory, err := validateDownloadDir(value)
	if err != nil {
		return DirectoryListing{}, err
	}
	info, err := os.Stat(directory)
	if err != nil {
		return DirectoryListing{}, mapDirectoryError(err, ErrDirectoryNotFound, "inspect directory")
	}
	if !info.IsDir() {
		return DirectoryListing{}, ErrInvalidDownloadDir
	}
	if err := ctx.Err(); err != nil {
		return DirectoryListing{}, err
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		return DirectoryListing{}, mapDirectoryError(err, ErrDirectoryNotFound, "read directory")
	}

	directories := make([]DirectoryEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() && utf8.ValidString(entry.Name()) {
			directories = append(directories, DirectoryEntry{
				Name: entry.Name(),
				Path: filepath.Join(directory, entry.Name()),
			})
		}
	}
	parentPath := filepath.Dir(directory)
	if parentPath == directory {
		parentPath = ""
	}
	return DirectoryListing{Path: directory, ParentPath: parentPath, Directories: directories}, nil
}

func (s *Service) generalValues(input GeneralInput) (map[string]string, error) {
	downloadDir, err := validateDownloadDir(input.DownloadDir)
	if err != nil {
		return nil, err
	}
	if input.DownloadConcurrency < 1 || input.DownloadConcurrency > MaxDownloadConcurrency {
		return nil, ErrInvalidConcurrency
	}
	if input.DownloadSpeedLimit < 0 || input.DownloadSpeedLimit > MaxDownloadSpeedLimit {
		return nil, ErrInvalidSpeedLimit
	}
	proxyURL := strings.TrimSpace(input.ProxyURL)
	if err := validateProxyURL(proxyURL); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(downloadDir, 0o700); err != nil {
		return nil, mapDirectoryError(err, ErrInvalidDownloadDir, "create download directory")
	}
	return map[string]string{
		keyDownloadDir:         downloadDir,
		keyProxyURL:            proxyURL,
		keyDownloadConcurrency: strconv.Itoa(input.DownloadConcurrency),
		keyDownloadSpeedLimit:  strconv.FormatInt(input.DownloadSpeedLimit, 10),
	}, nil
}

func (s *Service) telegramAPIValues(ctx context.Context, input TelegramAPIInput) (map[string]string, error) {
	if input.APIID == nil || *input.APIID <= 0 || *input.APIID > 2147483647 {
		return nil, ErrInvalidAPIID
	}

	values := map[string]string{keyAPIID: strconv.Itoa(*input.APIID)}
	apiHash := strings.TrimSpace(input.APIHash)
	replaceAPIHash := apiHash != ""
	if !replaceAPIHash {
		err := s.db.QueryRowContext(ctx,
			"SELECT setting_value FROM app_setting WHERE setting_key = ?", keyAPIHash,
		).Scan(&apiHash)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrInvalidAPIHash
		}
		if err != nil {
			return nil, fmt.Errorf("load Telegram API hash: %w", err)
		}
	}
	if !validAPIHash(apiHash) {
		return nil, ErrInvalidAPIHash
	}
	if replaceAPIHash {
		values[keyAPIHash] = apiHash
	}
	return values, nil
}

func (s *Service) upsert(ctx context.Context, values map[string]string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin settings update: %w", err)
	}
	defer tx.Rollback()
	for key, value := range values {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO app_setting (setting_key, setting_value, updated_at)
			VALUES (?, ?, CURRENT_TIMESTAMP)
			ON CONFLICT(setting_key) DO UPDATE SET
				setting_value = excluded.setting_value,
				updated_at = CURRENT_TIMESTAMP
		`, key, value); err != nil {
			return fmt.Errorf("save setting %s: %w", key, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit settings update: %w", err)
	}
	return nil
}

func (s *Service) load(ctx context.Context) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT setting_key, setting_value FROM app_setting
		WHERE setting_key IN (?, ?, ?, ?, ?, ?, ?)
	`, keyDownloadDir, keyProxyURL, keyDownloadConcurrency, keyDownloadSpeedLimit, keyAPIID, keyAPIHash, keyPhone)
	if err != nil {
		return nil, fmt.Errorf("load settings: %w", err)
	}
	defer rows.Close()
	values := make(map[string]string, 7)
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, fmt.Errorf("scan setting: %w", err)
		}
		values[key] = value
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate settings: %w", err)
	}
	return values, nil
}

func validateDownloadDir(value string) (string, error) {
	if value == "" || utf8.RuneCountInString(value) > 4096 || strings.ContainsAny(value, "\x00\r\n") {
		return "", ErrInvalidDownloadDir
	}
	absolute, err := filepath.Abs(value)
	if err != nil {
		return "", ErrInvalidDownloadDir
	}
	return filepath.Clean(absolute), nil
}

func mapDirectoryError(err, missingError error, operation string) error {
	switch {
	case errors.Is(err, os.ErrPermission):
		return ErrDirectoryUnreadable
	case errors.Is(err, os.ErrNotExist), errors.Is(err, syscall.ENOTDIR):
		return missingError
	case errors.Is(err, syscall.ELOOP), errors.Is(err, syscall.ENAMETOOLONG):
		return ErrInvalidDownloadDir
	default:
		return fmt.Errorf("%s: %w", operation, err)
	}
}

func validateProxyURL(value string) error {
	if value == "" {
		return nil
	}
	if len(value) > 2048 || strings.ContainsAny(value, "\x00\r\n") {
		return ErrInvalidProxy
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Hostname() == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") {
		return ErrInvalidProxy
	}
	switch strings.ToLower(parsed.Scheme) {
	case "socks5", "socks5h", "http", "https":
		return nil
	default:
		return ErrInvalidProxy
	}
}

func validAPIHash(value string) bool {
	if len(value) != 32 {
		return false
	}
	for _, r := range value {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	return true
}

func validPhone(value string) bool {
	if len(value) < 7 || len(value) > 16 || value[0] != '+' || value[1] == '0' {
		return false
	}
	for _, r := range value[1:] {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
