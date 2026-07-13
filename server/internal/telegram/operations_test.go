package telegram

import (
	"bytes"
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/gotd/td/tg"
)

func TestRateLimitedWriter(t *testing.T) {
	var output bytes.Buffer
	if writer := limitDownloadWriter(t.Context(), &output, 0); writer != &output {
		t.Fatal("zero speed limit added a writer wrapper")
	}

	payload := bytes.Repeat([]byte("x"), 20)
	started := time.Now()
	written, err := limitDownloadWriter(t.Context(), &output, 100).Write(payload)
	if err != nil {
		t.Fatalf("write limited payload: %v", err)
	}
	if written != len(payload) || !bytes.Equal(output.Bytes(), payload) {
		t.Fatalf("limited write = %d bytes %q", written, output.Bytes())
	}
	if elapsed := time.Since(started); elapsed < 150*time.Millisecond {
		t.Fatalf("limited write finished too quickly: %v", elapsed)
	}

	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	written, err = limitDownloadWriter(canceled, &bytes.Buffer{}, 1).Write([]byte("x"))
	if written != 0 || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled write = (%d, %v), want (0, context.Canceled)", written, err)
	}
}

func TestSelectGroupedMessages(t *testing.T) {
	grouped := func(id int, groupID int64) *tg.Message {
		message := &tg.Message{ID: id}
		if groupID != 0 {
			message.SetGroupedID(groupID)
		}
		return message
	}
	zeroGroupSelected := &tg.Message{ID: 2}
	zeroGroupSelected.SetGroupedID(0)
	zeroGroupCandidate := &tg.Message{ID: 1}
	zeroGroupCandidate.SetGroupedID(0)
	tests := []struct {
		name       string
		selected   *tg.Message
		candidates []*tg.Message
		wantIDs    []int
	}{
		{name: "message without group", selected: grouped(5, 0), candidates: []*tg.Message{grouped(4, 1)}, wantIDs: []int{5}},
		{name: "group flag is authoritative", selected: zeroGroupSelected, candidates: []*tg.Message{zeroGroupCandidate}, wantIDs: []int{1, 2}},
		{name: "matching group sorted and deduplicated", selected: grouped(5, 10), candidates: []*tg.Message{grouped(7, 10), grouped(4, 11), grouped(3, 10), grouped(5, 10)}, wantIDs: []int{3, 5, 7}},
		{name: "selected retained when history omits it", selected: grouped(9, 20), candidates: []*tg.Message{grouped(8, 20)}, wantIDs: []int{8, 9}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := selectGroupedMessages(tt.selected, tt.candidates)
			if len(got) != len(tt.wantIDs) {
				t.Fatalf("message count = %d, want %d", len(got), len(tt.wantIDs))
			}
			for index, message := range got {
				if message.ID != tt.wantIDs[index] {
					t.Fatalf("message %d ID = %d, want %d", index, message.ID, tt.wantIDs[index])
				}
			}
		})
	}
}

func TestLinkedFileItemsAcceptsDocumentsAndPhotos(t *testing.T) {
	document := &tg.Message{
		ID: 2,
		Media: &tg.MessageMediaDocument{Document: &tg.Document{
			ID:       20,
			MimeType: "application/pdf",
			Size:     12,
			Attributes: []tg.DocumentAttributeClass{
				&tg.DocumentAttributeFilename{FileName: "report.pdf"},
			},
		}},
	}
	photo := &tg.Message{
		ID: 3,
		Media: &tg.MessageMediaPhoto{Photo: &tg.Photo{
			ID: 30,
			Sizes: []tg.PhotoSizeClass{
				&tg.PhotoSize{Type: "x", W: 100, H: 100},
			},
		}},
	}
	items, err := linkedFileItems([]*tg.Message{{ID: 1}, document, photo}, &tg.InputPeerSelf{})
	if err != nil {
		t.Fatalf("select linked files: %v", err)
	}
	if len(items) != 2 || items[0].messageID != 2 || items[0].file.Name != "report.pdf" || items[0].size != 12 || items[1].messageID != 3 {
		t.Fatalf("linked files = %+v", items)
	}

	document.Noforwards = true
	if _, err := linkedFileItems([]*tg.Message{document}, &tg.InputPeerSelf{}); !errors.Is(err, ErrProtectedContent) {
		t.Fatalf("protected file error = %v, want ErrProtectedContent", err)
	}
}

func TestKnownTotalSize(t *testing.T) {
	if got := knownTotalSize([]downloadItem{{size: 10}, {size: 20}}); got != 30 {
		t.Fatalf("known total = %d, want 30", got)
	}
	if got := knownTotalSize([]downloadItem{{size: 10}, {size: 0}}); got != 0 {
		t.Fatalf("mixed known and unknown total = %d, want 0", got)
	}
}

func TestRangeSelectorUsesInclusiveBounds(t *testing.T) {
	byID, err := newRangeSelector("message_id", 10, 20)
	if err != nil {
		t.Fatalf("create ID selector: %v", err)
	}
	for _, test := range []struct {
		message        *tg.Message
		selected, done bool
	}{
		{message: &tg.Message{ID: 21}},
		{message: &tg.Message{ID: 20}, selected: true},
		{message: &tg.Message{ID: 10}, selected: true},
		{message: &tg.Message{ID: 9}, done: true},
	} {
		selected, done := byID.match(test.message)
		if selected != test.selected || done != test.done {
			t.Fatalf("ID %d matched (%t,%t), want (%t,%t)", test.message.ID, selected, done, test.selected, test.done)
		}
	}

	byTime, err := newRangeSelector("time", 100, 200)
	if err != nil {
		t.Fatalf("create time selector: %v", err)
	}
	if selected, done := byTime.match(&tg.Message{Date: 200}); !selected || done {
		t.Fatalf("time end matched (%t,%t), want (true,false)", selected, done)
	}
	if selected, done := byTime.match(&tg.Message{Date: 99}); selected || !done {
		t.Fatalf("time below start matched (%t,%t), want (false,true)", selected, done)
	}

	for _, input := range []struct {
		kind       string
		start, end int64
	}{
		{kind: "other", start: 1, end: 2},
		{kind: "time", start: 0, end: 2},
		{kind: "message_id", start: 2, end: 1},
		{kind: "message_id", start: 1, end: math.MaxInt32 + 1},
	} {
		if _, err := newRangeSelector(input.kind, input.start, input.end); err == nil {
			t.Fatalf("newRangeSelector(%q,%d,%d) succeeded", input.kind, input.start, input.end)
		}
	}
}
