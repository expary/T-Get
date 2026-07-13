package telegram

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"

	"github.com/gotd/td/telegram/deeplink"
)

var ErrInvalidLink = errors.New("invalid Telegram link")

type Link struct {
	Username  string
	ChannelID int64
	MessageID int
}

func (l Link) HasMessage() bool {
	return l.MessageID > 0
}

func ParseLink(raw string) (Link, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme != "https" {
		return Link{}, ErrInvalidLink
	}
	host := strings.ToLower(parsed.Hostname())
	if host != "t.me" && host != "www.t.me" && host != "telegram.me" && host != "www.telegram.me" {
		return Link{}, ErrInvalidLink
	}
	if _, hasComment := parsed.Query()["comment"]; hasComment {
		return Link{}, ErrInvalidLink
	}

	parts := strings.FieldsFunc(parsed.EscapedPath(), func(r rune) bool { return r == '/' })
	for i := range parts {
		value, decodeErr := url.PathUnescape(parts[i])
		if decodeErr != nil {
			return Link{}, ErrInvalidLink
		}
		parts[i] = value
	}
	if len(parts) > 0 && parts[0] == "s" {
		parts = parts[1:]
	}
	if len(parts) == 0 {
		return Link{}, ErrInvalidLink
	}

	if parts[0] == "c" {
		if len(parts) < 2 || len(parts) > 4 {
			return Link{}, ErrInvalidLink
		}
		channelID, parseErr := strconv.ParseInt(parts[1], 10, 64)
		if parseErr != nil || channelID <= 0 {
			return Link{}, ErrInvalidLink
		}
		link := Link{ChannelID: channelID}
		if len(parts) >= 3 {
			messageIndex := 2
			if len(parts) == 4 {
				if _, err := positiveInt(parts[2]); err != nil {
					return Link{}, ErrInvalidLink
				}
				messageIndex = 3
			}
			link.MessageID, err = positiveInt(parts[messageIndex])
			if err != nil {
				return Link{}, ErrInvalidLink
			}
		}
		return link, nil
	}

	if len(parts) > 3 || !validUsername(parts[0]) {
		return Link{}, ErrInvalidLink
	}
	link := Link{Username: parts[0]}
	if len(parts) >= 2 {
		messageIndex := 1
		if len(parts) == 3 {
			if _, err := positiveInt(parts[1]); err != nil {
				return Link{}, ErrInvalidLink
			}
			messageIndex = 2
		}
		link.MessageID, err = positiveInt(parts[messageIndex])
		if err != nil {
			return Link{}, ErrInvalidLink
		}
	}
	return link, nil
}

func ParseTarget(raw string) (Link, error) {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "@") {
		raw = strings.TrimPrefix(raw, "@")
	}
	if !strings.Contains(raw, "://") {
		if !validUsername(raw) {
			return Link{}, ErrInvalidLink
		}
		return Link{Username: raw}, nil
	}
	link, err := ParseLink(raw)
	if err != nil || link.HasMessage() {
		return Link{}, ErrInvalidLink
	}
	return link, nil
}

func positiveInt(raw string) (int, error) {
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 || value > math.MaxInt32 {
		return 0, fmt.Errorf("positive integer required")
	}
	return value, nil
}

func validUsername(value string) bool {
	return deeplink.ValidateDomain(value) == nil
}
