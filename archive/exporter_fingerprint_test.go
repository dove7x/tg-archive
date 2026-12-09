package archive

import "testing"

func TestNormalizeMediaKindCollapsesVocabularies(t *testing.T) {
	// The ingest side writes image/video/file; the MTProto read side yields
	// photo/doc. Fingerprints compare across both, so they must agree.
	pairs := [][2]string{
		{"image", "photo"},
		{"video", "video"},
		{"file", "doc"},
		{"audio", "voice"},
	}
	for _, p := range pairs {
		if a, b := normalizeMediaKind(p[0]), normalizeMediaKind(p[1]); a != b {
			t.Fatalf("normalizeMediaKind(%q)=%q != normalizeMediaKind(%q)=%q", p[0], a, p[1], b)
		}
	}
}

func TestContentFingerprintMatchesAcrossViews(t *testing.T) {
	// Same post seen from the archive row and from the destination chat must
	// produce the same fingerprint, otherwise dedupe never skips anything.
	cases := [][2]struct{ text, caption, kind string }{
		{{"", "ADN-821 无码", "image"}, {"ADN-821 无码", "", "photo"}},
		{{"hello", "", "video"}, {"hello", "", "video"}},
		{{"", "", "file"}, {"", "", "doc"}},
	}
	for _, pair := range cases {
		a := contentFingerprint(pair[0].text, pair[0].caption, pair[0].kind)
		b := contentFingerprint(pair[1].text, pair[1].caption, pair[1].kind)
		if a == "" || b == "" {
			t.Fatalf("fingerprint must not be empty for %+v / %+v", pair[0], pair[1])
		}
		if a != b {
			t.Fatalf("fingerprint mismatch: %q vs %q (%+v)", a, b, pair)
		}
	}
}

func TestContentFingerprintDistinguishes(t *testing.T) {
	a := contentFingerprint("ADN-821", "", "video")
	b := contentFingerprint("ADN-822", "", "video")
	if a == b {
		t.Fatal("different text must not collide")
	}
	c := contentFingerprint("ADN-821", "", "photo")
	if a == c {
		t.Fatal("different media kind must not collide")
	}
}

func TestContentFingerprintEmpty(t *testing.T) {
	if got := contentFingerprint("", "", ""); got != "" {
		t.Fatalf("empty post must yield empty fingerprint, got %q", got)
	}
	// Whitespace-only text is not content.
	if got := contentFingerprint("   \n\t ", "", ""); got != "" {
		t.Fatalf("whitespace-only must yield empty fingerprint, got %q", got)
	}
}

func TestBuildCommentText(t *testing.T) {
	// GetReplies returns newest-first; the renderer must flip to reading order
	// and number the lines so whitespace collapsing can't merge comments.
	got := buildCommentText(commentThread{lines: []string{"第三条", "第二条", "第一条"}})
	want := "📝 评论区\n1. 第一条\n2. 第二条\n3. 第三条"
	if got != want {
		t.Fatalf("buildCommentText:\n got %q\nwant %q", got, want)
	}

	// Password lines are hoisted to the top with a 🔑 header, ordinary comments
	// follow. This is the whole point: a key buried in chatter stays visible.
	got = buildCommentText(commentThread{
		keys:  []string{"解压密码 1024"},
		lines: []string{"最新一条", "感谢分享"},
	})
	want = "🔑 解压密码\n1. 解压密码 1024\n\n📝 评论区\n1. 感谢分享\n2. 最新一条"
	if got != want {
		t.Fatalf("buildCommentText keys:\n got %q\nwant %q", got, want)
	}

	if got := buildCommentText(commentThread{}); got != "" {
		t.Fatalf("empty thread must render empty, got %q", got)
	}
}

func TestIsPassKeyLine(t *testing.T) {
	hits := []string{
		"解压密码：1024",
		"提取码 6666",
		"解压码是abcd",
		"password: hunter2",
		"passwd=123456",
		"pwd: 888888",
		"密碼 abc",
	}
	misses := []string{
		"感谢分享",
		"这个片源不错",
		"passed all checks",  // "pass" 不能命中 "passed"
		"keyboard",           // 裸 "key" 不是关键词
		"有没有字幕？",
	}
	for _, h := range hits {
		if !isPassKeyLine(h) {
			t.Errorf("isPassKeyLine(%q) should be true", h)
		}
	}
	for _, m := range misses {
		if isPassKeyLine(m) {
			t.Errorf("isPassKeyLine(%q) should be false", m)
		}
	}
}
