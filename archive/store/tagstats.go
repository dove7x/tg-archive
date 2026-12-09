package store

import (
	"context"
	"regexp"
	"sort"
	"strings"
)

// TagCount is one hashtag and how often it appears in a chat.
type TagCount struct {
	Tag   string `json:"tag"`
	Count int    `json:"count"`
}

var hashtagFind = regexp.MustCompile(`#([\p{L}\p{N}_]{2,})`)

// ChatHashtags counts the hashtags used in a chat's most recent messages.
//
// The point is to learn how a source actually tags its posts before deciding
// how to route them: the topic names an operator writes rarely match the
// hashtags a channel uses verbatim, and guessing produces silent no-matches.
func (s *Store) ChatHashtags(ctx context.Context, chatID int64, limit int) ([]TagCount, int, error) {
	if limit <= 0 || limit > 20000 {
		limit = 5000
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT text,caption FROM messages WHERE chat_id=? AND deleted=0 ORDER BY date DESC LIMIT ?`, chatID, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	counts := map[string]int{}
	scanned := 0
	for rows.Next() {
		var text, caption string
		if err := rows.Scan(&text, &caption); err != nil {
			return nil, 0, err
		}
		scanned++
		for _, src := range []string{text, caption} {
			if src == "" {
				continue
			}
			for _, m := range hashtagFind.FindAllStringSubmatch(src, -1) {
				tag := strings.ToLower(m[1])
				if tag == "" {
					continue
				}
				counts[tag]++
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	out := make([]TagCount, 0, len(counts))
	for tag, n := range counts {
		out = append(out, TagCount{Tag: tag, Count: n})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Tag < out[j].Tag
	})
	return out, scanned, nil
}
