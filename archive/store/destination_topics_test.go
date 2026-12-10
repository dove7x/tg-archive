package store

import (
	"context"
	"testing"
)

func TestSplitTopicKeywords(t *testing.T) {
	cases := []struct {
		title string
		want  []string
	}{
		{"网红/秀人/模特/写真/COS", []string{"网红", "秀人", "模特", "写真", "cos"}},
		{"日本/素人/fc2/无码", []string{"日本", "素人", "fc2", "无码"}},
		{"网红，主播、舞蹈", []string{"网红", "主播", "舞蹈"}},
		{"#话题 单个词", []string{"话题", "单个词"}},
		{"", nil},
		{"///", nil},
		{"重复/重复/重复", []string{"重复"}},
	}
	for _, c := range cases {
		got := SplitTopicKeywords(c.title)
		if len(got) != len(c.want) {
			t.Fatalf("SplitTopicKeywords(%q) = %v, want %v", c.title, got, c.want)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Fatalf("SplitTopicKeywords(%q)[%d] = %q, want %q", c.title, i, got[i], c.want[i])
			}
		}
	}
}

func TestPickTopicLongestKeywordWins(t *testing.T) {
	// Two topics share the broad word 网红; a post tagged 福利姬 must land in the
	// specific topic, not whichever is listed first.
	topics := []DestinationTopic{
		{TopicID: 10, Title: "网红/秀人/模特/写真/COS", Keywords: SplitTopicKeywords("网红/秀人/模特/写真/COS")},
		{TopicID: 20, Title: "网红/福利姬/抖音风/推特", Keywords: SplitTopicKeywords("网红/福利姬/抖音风/推特")},
	}
	if got := PickTopic(topics, []string{"福利姬"}, "新片 #福利姬"); got != 20 {
		t.Fatalf("expected topic 20 for #福利姬, got %d", got)
	}
	if got := PickTopic(topics, []string{"写真"}, "#写真"); got != 10 {
		t.Fatalf("expected topic 10 for #写真, got %d", got)
	}
	// Broad tag alone is ambiguous; deterministic result means "some topic", not 0.
	if got := PickTopic(topics, []string{"网红"}, "网红合集"); got == 0 {
		t.Fatalf("broad tag should still match a topic")
	}
	// No hashtag and no keyword in text: General.
	if got := PickTopic(topics, nil, "完全无关的内容"); got != 0 {
		t.Fatalf("expected General (0) for unrelated text, got %d", got)
	}
	// Text matching works without hashtags too.
	if got := PickTopic(topics, nil, "这本写真集不错"); got != 10 {
		t.Fatalf("expected text match to topic 10, got %d", got)
	}
}

func TestPickTopicEmpty(t *testing.T) {
	if got := PickTopic(nil, []string{"x"}, "x"); got != 0 {
		t.Fatalf("no topics must yield 0 (General), got %d", got)
	}
}
func TestPickTopicWithOverrides(t *testing.T) {
	topics := []DestinationTopic{
		{TopicID: 10, Title: "写真", Keywords: SplitTopicKeywords("写真")},
		{TopicID: 20, Title: "素人", Keywords: SplitTopicKeywords("素人")},
	}
	// Operator pinned #kiki to topic 20; the tag matches no keyword itself, so
	// only the override can route it.
	overrides := map[string]int{"kiki": 20}
	if got := PickTopicWithOverrides(topics, overrides, []string{"kiki"}, "#kiki 新作"); got != 20 {
		t.Fatalf("override should win, got %d", got)
	}
	// Override beats keyword matching even when a keyword would match elsewhere.
	overrides["写真"] = 20
	if got := PickTopicWithOverrides(topics, overrides, []string{"写真"}, "#写真"); got != 20 {
		t.Fatalf("explicit mapping must beat keyword match, got %d", got)
	}
	// A mapping to a topic that no longer exists must not swallow the post.
	overrides = map[string]int{"ashley": 999}
	if got := PickTopicWithOverrides(topics, overrides, []string{"ashley"}, "无关内容"); got != 0 {
		t.Fatalf("stale override must fall back to General, got %d", got)
	}
	// No overrides at all behaves exactly like PickTopic.
	if got := PickTopicWithOverrides(topics, nil, []string{"素人"}, "#素人"); got != 20 {
		t.Fatalf("fallback keyword match failed, got %d", got)
	}
}

func TestPickTopicWithOverridesGeneral(t *testing.T) {
	topics := []DestinationTopic{
		{TopicID: 10, Title: "写真", Keywords: SplitTopicKeywords("写真")},
		{TopicID: 20, Title: "素人", Keywords: SplitTopicKeywords("素人")},
	}
	// 显式把 #写真 钉在 General(tid=1) 上，是为了防止它被关键词误路到话题 10；
	// 该映射必须立即生效，而不是被 `tid > 1` 丢弃后掉进关键词匹配。
	overrides := map[string]int{"写真": 1}
	if got := PickTopicWithOverrides(topics, overrides, []string{"写真"}, "#写真"); got != 1 {
		t.Fatalf("explicit General pin should return 1, got %d", got)
	}
	// tid==0 是脏数据/「删除映射」占位，不是真实映射：忽略并退回关键词匹配。
	overrides = map[string]int{"写真": 0}
	if got := PickTopicWithOverrides(topics, overrides, []string{"写真"}, "#写真"); got != 10 {
		t.Fatalf("tid=0 must be ignored, keyword match should land topic 10, got %d", got)
	}
	// 话题缓存空时，General 仍然存在，显式 General 映射同样必须生效。
	var noCache []DestinationTopic
	overrides = map[string]int{"kiki": 1}
	if got := PickTopicWithOverrides(noCache, overrides, []string{"kiki"}, "#kiki"); got != 1 {
		t.Fatalf("no-cache General pin should return 1, got %d", got)
	}
}

func TestSetTagTopicOverridesSignature(t *testing.T) {
	// Compile-time guard: bulk write takes (id, tags, topicID) and reports how
	// many tags it touched, so the API can echo a count back to the operator.
	var _ func(*Store, context.Context, int64, []string, int) (int, error) = (*Store).SetTagTopicOverrides
}

func TestPickTopicWithOverridesWithoutCache(t *testing.T) {
	// 话题缓存空（从没「同步话题」或同步失败），但操作者手动配过映射：
	// 映射必须仍然生效，否则全落 General。
	var topics []DestinationTopic
	overrides := map[string]int{"kiki": 2, "ashley": 3}
	if got := PickTopicWithOverrides(topics, overrides, []string{"kiki"}, "#kiki 新作"); got != 2 {
		t.Fatalf("no-cache override should route to topic 2, got %d", got)
	}
	if got := PickTopicWithOverrides(topics, overrides, []string{"ashley"}, ""); got != 3 {
		t.Fatalf("no-cache override should route to topic 3, got %d", got)
	}
	// 无匹配仍回退 General
	if got := PickTopicWithOverrides(topics, overrides, []string{"nobody"}, "无关"); got != 0 {
		t.Fatalf("unmapped should fall to General (0), got %d", got)
	}
}

func TestImportTagTopicMapping(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	destID, err := s.AddDestination(ctx, "个人私密", "telegram", ptrInt64(-1002912470299))
	if err != nil {
		t.Fatal(err)
	}
	// 模拟「同步话题」缓存
	if err := s.ReplaceDestinationTopics(ctx, destID, []DestinationTopic{
		{TopicID: 2, Title: "日本/素人/fc2/无码", Keywords: SplitTopicKeywords("日本/素人/fc2/无码")},
		{TopicID: 3, Title: "网红/福利姬/抖音风/推特", Keywords: SplitTopicKeywords("网红/福利姬/抖音风/推特")},
	}); err != nil {
		t.Fatal(err)
	}
	imported, failed, err := s.ImportTagTopicMapping(ctx, destID, []TagTopicImportRow{
		{Tag: "#kiki", Topic: "网红/福利姬/抖音风/推特"},
		{Tag: "ashley", Topic: "网红/福利姬/抖音风/推特"},
		{Tag: "adn", Topic: "日本/素人/fc2/无码"},
		{Tag: "nobody", Topic: "不存在的主题"}, // 标题对不上 → 失败
	})
	if err != nil {
		t.Fatal(err)
	}
	if imported != 3 {
		t.Fatalf("imported=%d, want 3", imported)
	}
	if len(failed) != 1 || failed[0] != "nobody → 不存在的主题" {
		t.Fatalf("failed=%v, want [nobody → 不存在的主题]", failed)
	}
	overrides, err := s.TagTopicOverrides(ctx, destID)
	if err != nil {
		t.Fatal(err)
	}
	if overrides["kiki"] != 3 || overrides["ashley"] != 3 || overrides["adn"] != 2 {
		t.Fatalf("overrides=%v", overrides)
	}
}

