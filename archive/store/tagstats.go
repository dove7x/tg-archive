package store

import (
	"context"
	"regexp"
	"sort"
)

// TagCount is one hashtag and how often it appears in a chat.
type TagCount struct {
	Tag   string `json:"tag"`
	Count int    `json:"count"`
}

var hashtagFind = regexp.MustCompile(`#([\p{L}\p{N}_]{2,})`)

// Tag scan window bounds. The floor is the default when the caller passes no
// limit; the ceiling caps a single scan so it cannot drag the whole archive
// into memory.
const (
	tagScanDefaultLimit = 5000
	tagScanMaxLimit     = 20000
)

// tagScanLimit normalises a caller-provided scan window. 0/负数 = 默认值；
// 超上限钳到上限而不是重置成更小的默认值，否则「导出 CSV」与「屏幕分析」
// 覆盖的消息数量不一致，操作者会误以为已经导全。
func tagScanLimit(limit int) int {
	if limit <= 0 {
		return tagScanDefaultLimit
	}
	if limit > tagScanMaxLimit {
		return tagScanMaxLimit
	}
	return limit
}

// ChatHashtags counts the hashtags used in a chat's most recent messages.
//
// The point is to learn how a source actually tags its posts before deciding
// how to route them: the topic names an operator writes rarely match the
// hashtags a channel uses verbatim, and guessing produces silent no-matches.
func (s *Store) ChatHashtags(ctx context.Context, chatID int64, limit int) ([]TagCount, int, error) {
	limit = tagScanLimit(limit)
	rows, err := s.db.QueryContext(ctx,
		`SELECT m.text, m.caption, COALESCE((SELECT me.file_name FROM media me WHERE me.message_rowid=m.id ORDER BY me.id LIMIT 1),'')
		 FROM messages m WHERE m.chat_id=? AND m.deleted=0 ORDER BY m.date DESC LIMIT ?`, chatID, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	counts := map[string]int{}
	scanned := 0
	for rows.Next() {
		var text, caption, fileName string
		if err := rows.Scan(&text, &caption, &fileName); err != nil {
			return nil, 0, err
		}
		scanned++
		// 每个 token（#标签 / 番号前缀与完整码 / 文件名词）都计入，来源
		// 越全，操作者做映射时看到的候选越完整，漏配越少。
		for _, tag := range ContentTags(text, caption, fileName) {
			counts[tag]++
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
