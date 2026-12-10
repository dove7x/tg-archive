package store

import (
	"reflect"
	"testing"
)

func TestContentTags(t *testing.T) {
	cases := []struct {
		name                string
		text, caption, file string
		want                []string
	}{
		{
			"番号在caption + 多标签",
			"530v 看图", "#kiki #ashley ADN-821 无码", "ADN-821.mp4",
			[]string{"kiki", "ashley", "adn", "adn-821"},
		},
		{
			"番号只在文件名",
			"", "压缩包 拔作", "WAAA-714.rar",
			[]string{"waaa", "waaa-714"},
		},
		{
			"FC2 序号长番号",
			"", "FC2-PPV-1234567", "",
			[]string{"fc2", "ppv", "fc2-ppv", "fc2-ppv-1234567"},
		},
		{
			"纯噪音被过滤",
			"", "", "1234567890.mp4",
			nil,
		},
	}
	for _, c := range cases {
		got := ContentTags(c.text, c.caption, c.file)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n got %v\nwant %v", c.name, got, c.want)
		}
	}
}

func TestContentTagsSerialPrefix(t *testing.T) {
	// 前缀是路由主力：adn-821 和 adn-822 都应该能靠 "adn" 命中同一个系列话题
	got := ContentTags("", "ADN-821", "")
	found := false
	for _, g := range got {
		if g == "adn" {
			found = true
		}
	}
	if !found {
		t.Fatalf("预期提取番号前缀 adn，got %v", got)
	}
}
