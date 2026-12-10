package store

import (
	"context"
	"testing"
	"time"
)

func TestTagScanLimit(t *testing.T) {
	cases := []struct {
		in, want int
	}{
		{0, 5000}, {-1, 5000}, {-999, 5000},
		{1, 1}, {5000, 5000}, {10000, 10000},
		{20000, 20000}, {20001, 20000}, {100000, 20000},
	}
	for _, c := range cases {
		if got := tagScanLimit(c.in); got != c.want {
			t.Errorf("tagScanLimit(%d)=%d, want %d", c.in, got, c.want)
		}
	}
}

func TestChatHashtagsCountsAndOrder(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	messages := []string{"#kiki #ashley", "#kiki", "#ashley ADN-821"}
	for i, text := range messages {
		if err := s.UpsertMessage(ctx, Message{
			ChatID: 99, MessageID: i + 1, SenderID: 1,
			Date: time.Unix(int64(i+1), 0), Text: text,
		}); err != nil {
			t.Fatal(err)
		}
	}

	tags, scanned, err := s.ChatHashtags(ctx, 99, 0)
	if err != nil {
		t.Fatal(err)
	}
	if scanned != 3 {
		t.Fatalf("scanned=%d, want 3", scanned)
	}
	got := map[string]int{}
	for _, tc := range tags {
		got[tc.Tag] = tc.Count
	}
	want := map[string]int{"kiki": 2, "ashley": 2, "adn": 1, "adn-821": 1}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("tag %q count=%d, want %d (all: %v)", k, got[k], v, got)
		}
	}
	// Count desc first, then tag ascending: ashley and kiki tie at 2, so the
	// alphabetical name breaks the tie.
	if len(tags) == 0 || tags[0].Tag != "ashley" {
		t.Fatalf("first tag=%+v, want ashley (tie broken by name)", tags)
	}
}
