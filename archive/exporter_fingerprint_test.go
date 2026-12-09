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
