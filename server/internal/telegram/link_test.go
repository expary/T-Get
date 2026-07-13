package telegram

import "testing"

func TestParseLink(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    Link
		wantErr bool
	}{
		{name: "public message", raw: "https://t.me/example_channel/42?single", want: Link{Username: "example_channel", MessageID: 42}},
		{name: "public topic message", raw: "https://t.me/example_channel/7/42", want: Link{Username: "example_channel", MessageID: 42}},
		{name: "public chat", raw: "https://telegram.me/example_channel", want: Link{Username: "example_channel"}},
		{name: "preview", raw: "https://t.me/s/example_channel/9", want: Link{Username: "example_channel", MessageID: 9}},
		{name: "private message", raw: "https://t.me/c/123456/78", want: Link{ChannelID: 123456, MessageID: 78}},
		{name: "private topic message", raw: "https://t.me/c/123456/7/78", want: Link{ChannelID: 123456, MessageID: 78}},
		{name: "private chat", raw: "https://t.me/c/123456", want: Link{ChannelID: 123456}},
		{name: "http rejected", raw: "http://t.me/example/1", wantErr: true},
		{name: "foreign host", raw: "https://example.com/example/1", wantErr: true},
		{name: "invite unsupported", raw: "https://t.me/+invite", wantErr: true},
		{name: "missing message", raw: "https://t.me/example/0", wantErr: true},
		{name: "invalid public topic", raw: "https://t.me/example/topic/1", wantErr: true},
		{name: "invalid private topic", raw: "https://t.me/c/123456/0/1", wantErr: true},
		{name: "message id overflow", raw: "https://t.me/example/2147483648", wantErr: true},
		{name: "discussion comment unsupported", raw: "https://t.me/example/42?comment=7", wantErr: true},
		{name: "blank discussion comment unsupported", raw: "https://t.me/example?comment=", wantErr: true},
		{name: "unicode username rejected", raw: "https://t.me/中文群/1", wantErr: true},
		{name: "numeric username rejected", raw: "https://t.me/123group/1", wantErr: true},
		{name: "double underscore rejected", raw: "https://t.me/example__group/1", wantErr: true},
		{name: "long username rejected", raw: "https://t.me/abcdefghijklmnopqrstuvwxyz1234567/1", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseLink(tt.raw)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseLink(%q) succeeded: %#v", tt.raw, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseLink(%q): %v", tt.raw, err)
			}
			if got != tt.want {
				t.Fatalf("ParseLink(%q) = %#v, want %#v", tt.raw, got, tt.want)
			}
		})
	}
}

func TestParseTarget(t *testing.T) {
	tests := []struct {
		raw     string
		want    Link
		wantErr bool
	}{
		{raw: "@example_channel", want: Link{Username: "example_channel"}},
		{raw: "example_channel", want: Link{Username: "example_channel"}},
		{raw: "https://t.me/example_channel", want: Link{Username: "example_channel"}},
		{raw: "https://t.me/c/123456", want: Link{ChannelID: 123456}},
		{raw: "https://t.me/example_channel/42", wantErr: true},
		{raw: "https://t.me/+invite", wantErr: true},
		{raw: "@中文群", wantErr: true},
		{raw: "123target", wantErr: true},
		{raw: "", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			got, err := ParseTarget(tt.raw)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseTarget(%q) succeeded: %#v", tt.raw, got)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("ParseTarget(%q) = (%#v, %v), want %#v", tt.raw, got, err, tt.want)
			}
		})
	}
}
