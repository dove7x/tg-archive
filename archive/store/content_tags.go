package store

import (
	"path/filepath"
	"regexp"
	"strings"
)

// serialRE matches an adult-video / media serial number: ADN-821, ABF-403,
// WAAA-714, FC2-PPV-1234567. The prefix is the studio/series — far more
// reusable for routing than the per-performer hashtag — so both the bare
// prefix and the full code are kept.
var serialRE = regexp.MustCompile(`\b([A-Za-z0-9]{2,8}(?:-[A-Za-z0-9]{2,8})*)-(\d{2,8})\b`)

// tagSplitRE splits a file name into words on any non-alphanumeric run.
var tagSplitRE = regexp.MustCompile(`[^0-9A-Za-z\p{Han}]+`)

// ContentTags gathers every token of a post that can steer topic routing:
// #hashtags from text/caption, serial prefixes and full codes, and the words
// of the attached file name. A channel post usually carries more than one
// signal (hashtag + serial in the caption + the file name), so collecting all
// of them instead of only the hashtags is what keeps a router from dropping
// material into General for want of one missing tag.
func ContentTags(text, caption, fileName string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		s = strings.ToLower(strings.Trim(strings.TrimSpace(s), "#.-_ "))
		if s == "" || seen[s] {
			return
		}
		r := []rune(s)
		if len(r) < 2 || len(r) > 40 {
			return
		}
		digits := true
		for _, c := range r {
			if c < '0' || c > '9' {
				digits = false
				break
			}
		}
		if digits {
			return
		}
		seen[s] = true
		out = append(out, s)
	}

	body := strings.TrimSpace(text + " " + caption)
	for _, hit := range hashtagFind.FindAllStringSubmatch(body, -1) {
		add(hit[1])
	}
	for _, hit := range serialRE.FindAllStringSubmatch(body+" "+fileName, -1) {
		prefix := strings.ToLower(hit[1])
		// 多段前缀（FC2-PPV）每一段都算：话题可能以 "fc2" 或 "ppv" 命名。
		for _, seg := range strings.Split(prefix, "-") {
			if seg != "" {
				add(seg)
			}
		}
		add(prefix)
		add(prefix + "-" + hit[2])
	}
	base := strings.TrimSuffix(strings.ToLower(fileName), filepath.Ext(fileName))
	for _, part := range tagSplitRE.Split(base, -1) {
		add(part)
	}
	return out
}
