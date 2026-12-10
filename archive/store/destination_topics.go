package store

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

// DestinationTopic is one forum topic of a destination supergroup.
//
// TopicID is the top-message id of the topic, which messages.forwardMessages
// takes as TopMsgID; Keywords is the title split into matchable terms.
type DestinationTopic struct {
	TopicID  int      `json:"topic_id"`
	Title    string   `json:"title"`
	Keywords []string `json:"keywords"`
}

// SplitTopicKeywords turns a topic title into matchable terms.
//
// Operators name topics like "网红/秀人/模特/写真/COS", so the separators are
// the meaningful part: splitting on them yields the tags a post would carry.
func SplitTopicKeywords(title string) []string {
	f := func(r rune) bool {
		switch r {
		case '/', '\\', '|', '、', '，', ',', ';', '；', '·', '•', ' ', '\u3000', '+', '＆', '&':
			return true
		}
		return false
	}
	seen := map[string]bool{}
	var out []string
	for _, part := range strings.FieldsFunc(title, f) {
		k := strings.ToLower(strings.TrimSpace(part))
		k = strings.TrimPrefix(k, "#")
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, k)
	}
	return out
}

// ReplaceDestinationTopics overwrites the cached topic list of one destination.
func (s *Store) ReplaceDestinationTopics(ctx context.Context, destinationID int64, topics []DestinationTopic) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM destination_topics WHERE destination_id=?`, destinationID); err != nil {
		return err
	}
	now := time.Now().Unix()
	for _, t := range topics {
		kw, _ := json.Marshal(t.Keywords)
		if _, err := tx.ExecContext(ctx,
			`INSERT OR REPLACE INTO destination_topics(destination_id,topic_id,title,keywords_json,updated_at) VALUES(?,?,?,?,?)`,
			destinationID, t.TopicID, t.Title, string(kw), now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DestinationTopics lists the cached topics of one destination.
func (s *Store) DestinationTopics(ctx context.Context, destinationID int64) ([]DestinationTopic, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT topic_id,title,keywords_json FROM destination_topics WHERE destination_id=? ORDER BY topic_id`, destinationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DestinationTopic
	for rows.Next() {
		var t DestinationTopic
		var kw string
		if err := rows.Scan(&t.TopicID, &t.Title, &kw); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(kw), &t.Keywords)
		out = append(out, t)
	}
	return out, rows.Err()
}

// PickTopic chooses the forum topic a post belongs in.
//
// Matching is deliberately "longest keyword wins": operator topics share broad
// words (several start with 网红), so a post tagged #福利姬 must land in
// "网红/福利姬/抖音风/推特" rather than whichever broad topic is listed first.
// It returns 0 when nothing matches, which means "post to General".
func PickTopic(topics []DestinationTopic, tags []string, text string) int {
	if len(topics) == 0 {
		return 0
	}
	lower := strings.ToLower(text)
	best, bestLen := 0, 0
	for _, t := range topics {
		for _, kw := range t.Keywords {
			if kw == "" {
				continue
			}
			hit := false
			for _, tag := range tags {
				if tag == kw {
					hit = true
					break
				}
			}
			if !hit && len([]rune(kw)) >= 2 {
				hit = strings.Contains(lower, kw)
			}
			// A hit on the longest keyword is the most specific one; ties keep
			// the earlier topic so the choice stays deterministic.
			if hit && len([]rune(kw)) > bestLen {
				best, bestLen = t.TopicID, len([]rune(kw))
			}
		}
	}
	return best
}

// ReplaceDestinationFingerprints stores the content fingerprints a destination
// already holds. Replaced wholesale: the scan is authoritative for the sample
// window it read.
func (s *Store) ReplaceDestinationFingerprints(ctx context.Context, destinationID int64, fps []string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM destination_fingerprints WHERE destination_id=?`, destinationID); err != nil {
		return err
	}
	now := time.Now().Unix()
	for _, fp := range fps {
		if fp == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO destination_fingerprints(destination_id,fp,created_at) VALUES(?,?,?)`,
			destinationID, fp, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// HasDestinationFingerprint reports whether the destination already holds this
// exact content.
func (s *Store) HasDestinationFingerprint(ctx context.Context, destinationID int64, fp string) (bool, error) {
	if fp == "" {
		return false, nil
	}
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM destination_fingerprints WHERE destination_id=? AND fp=?`,
		destinationID, fp).Scan(&n)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// CountDestinationFingerprints reports how many fingerprints are cached.
func (s *Store) CountDestinationFingerprints(ctx context.Context, destinationID int64) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM destination_fingerprints WHERE destination_id=?`, destinationID).Scan(&n)
	return n, err
}

// SetTagTopicOverride pins a hashtag to a specific topic of a destination.
// topicID 0 removes the override.
func (s *Store) SetTagTopicOverride(ctx context.Context, destinationID int64, tag string, topicID int) error {
	tag = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(tag, "#")))
	if tag == "" {
		return nil
	}
	if topicID <= 0 {
		_, err := s.db.ExecContext(ctx,
			`DELETE FROM tag_topic_overrides WHERE destination_id=? AND tag=?`, destinationID, tag)
		return err
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT OR REPLACE INTO tag_topic_overrides(destination_id,tag,topic_id,created_at) VALUES(?,?,?,?)`,
		destinationID, tag, topicID, time.Now().Unix())
	return err
}

// TagTopicOverrides returns tag -> topic_id for one destination.
func (s *Store) TagTopicOverrides(ctx context.Context, destinationID int64) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT tag,topic_id FROM tag_topic_overrides WHERE destination_id=?`, destinationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var tag string
		var tid int
		if err := rows.Scan(&tag, &tid); err != nil {
			return nil, err
		}
		out[tag] = tid
	}
	return out, rows.Err()
}

// PickTopicWithOverrides applies operator mappings before falling back to
// keyword matching. An explicit mapping always wins: the operator knows that
// #kiki belongs in a particular topic, and keyword guessing must not override
// that decision.
func PickTopicWithOverrides(topics []DestinationTopic, overrides map[string]int, tags []string, text string) int {
	// 操作者手动指定的 tag→topic 是明确意图，不能因为话题缓存失效就被
	// 静默丢进 General。缓存（destination_topics）只在「同步话题」成功时才
	// 有值；一旦它空，valid 就全空，连带手动映射一起失效——这正是"明明
	// 配了映射却全进 General"的根因。所以：有缓存时校验有效性，缓存空时
	// 直接信任显式配置的 topic_id。
	hasTopics := len(topics) > 0
	valid := make(map[int]bool, len(topics))
	for _, t := range topics {
		valid[t.TopicID] = true
	}
	for _, tag := range tags {
		tid, ok := overrides[strings.ToLower(tag)]
		if !ok {
			continue
		}
		// tid<=0 是脏数据/「删除映射」占位，不是真实映射，跳过让下一条标签
		// 或关键词匹配接管。
		if tid <= 0 {
			continue
		}
		// tid==1 是显式「General」：操作者把某标签钉在 General 上，是为了
		// 防止它被关键词误路到别的非 General 话题。General 始终存在，无需
		// 校验缓存，且必须立即返回，否则会继续掉进 PickTopic 的关键词匹配。
		if tid == 1 {
			return 1
		}
		if hasTopics && !valid[tid] {
			continue // 话题已不存在/已变号：这条映射作废，试下一条标签
		}
		return tid
	}
	return PickTopic(topics, tags, text)
}

// SetTagTopicOverrides applies the same topic to many tags at once. Operators
// routinely have dozens of name tags to file under one topic; one row per
// round trip would be unusable from the phone UI.
func (s *Store) SetTagTopicOverrides(ctx context.Context, destinationID int64, tags []string, topicID int) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	now := time.Now().Unix()
	n := 0
	for _, raw := range tags {
		tag := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(raw, "#")))
		if tag == "" {
			continue
		}
		if topicID <= 0 {
			if _, err := tx.ExecContext(ctx,
				`DELETE FROM tag_topic_overrides WHERE destination_id=? AND tag=?`, destinationID, tag); err != nil {
				return n, err
			}
		} else {
			if _, err := tx.ExecContext(ctx,
				`INSERT OR REPLACE INTO tag_topic_overrides(destination_id,tag,topic_id,created_at) VALUES(?,?,?,?)`,
				destinationID, tag, topicID, now); err != nil {
				return n, err
			}
		}
		n++
	}
	return n, tx.Commit()
}

// TagTopicImportRow is one operator-filled mapping from the exported CSV:
// a tag plus the topic title it belongs in.
type TagTopicImportRow struct {
	Tag   string `json:"tag"`
	Topic string `json:"topic"`
}

// ImportTagTopicMapping applies a batch of tag→topic mappings keyed by topic
// title. Rows whose title does not match a cached topic are skipped and
// reported, so a typo in the spreadsheet can never half-route a tag silently.
func (s *Store) ImportTagTopicMapping(ctx context.Context, destinationID int64, rows []TagTopicImportRow) (int, []string, error) {
	topics, err := s.DestinationTopics(ctx, destinationID)
	if err != nil {
		return 0, nil, err
	}
	byTitle := make(map[string]int, len(topics))
	for _, t := range topics {
		byTitle[strings.ToLower(strings.TrimSpace(t.Title))] = t.TopicID
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = tx.Rollback() }()
	now := time.Now().Unix()
	imported := 0
	var failed []string
	for _, r := range rows {
		tag := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(r.Tag, "#")))
		if tag == "" {
			continue
		}
		topicID, ok := byTitle[strings.ToLower(strings.TrimSpace(r.Topic))]
		if !ok || topicID <= 0 {
			failed = append(failed, tag+" → "+r.Topic)
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT OR REPLACE INTO tag_topic_overrides(destination_id,tag,topic_id,created_at) VALUES(?,?,?,?)`,
			destinationID, tag, topicID, now); err != nil {
			return imported, failed, err
		}
		imported++
	}
	if err := tx.Commit(); err != nil {
		return imported, failed, err
	}
	return imported, failed, nil
}
