package archive

import (
	"fmt"
	"reflect"
	"sync"
	"testing"
)

func TestLogRingTruncatesToMax(t *testing.T) {
	r := newLogRing(3)
	if _, err := r.Write([]byte("one\ntwo\nthree\nfour\nfive\n")); err != nil {
		t.Fatal(err)
	}
	want := []string{"three", "four", "five"}
	if got := r.Lines(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Lines() = %v, want %v", got, want)
	}
}

func TestLogRingHandlesLineEndingsAndBlanks(t *testing.T) {
	r := newLogRing(100)
	// Embedded blank lines and \r\n are dropped/normalised so the UI text block
	// is not littered with empty rows; a trailing newline adds no empty entry.
	if _, err := r.Write([]byte("a\r\n\r\nb\n\nc\n")); err != nil {
		t.Fatal(err)
	}
	want := []string{"a", "b", "c"}
	if got := r.Lines(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Lines() = %v, want %v", got, want)
	}
}

func TestLogRingWriteReportsFullByteCount(t *testing.T) {
	r := newLogRing(10)
	for _, in := range []string{"x\n", "", "long line without newline"} {
		n, err := r.Write([]byte(in))
		if err != nil {
			t.Fatal(err)
		}
		if n != len(in) {
			t.Fatalf("Write(%q) n=%d, want %d", in, n, len(in))
		}
	}
	got := r.Lines()
	if len(got) != 2 {
		t.Fatalf("Lines() = %v, want 2 entries (blank dropped)", got)
	}
}

func TestLogRingClear(t *testing.T) {
	r := newLogRing(5)
	_, _ = r.Write([]byte("a\nb\n"))
	if len(r.Lines()) == 0 {
		t.Fatal("expected lines before Clear")
	}
	r.Clear()
	if got := r.Lines(); len(got) != 0 {
		t.Fatalf("Clear left %v", got)
	}
}

func TestLogRingLinesReturnsCopy(t *testing.T) {
	r := newLogRing(10)
	_, _ = r.Write([]byte("a\nb\n"))
	lines := r.Lines()
	lines[0] = "MUTATED"
	if got := r.Lines(); got[0] != "a" {
		t.Fatalf("Lines returned the backing array: %v", got)
	}
}

func TestLogRingConcurrentWrites(t *testing.T) {
	r := newLogRing(50)
	const writers = 8
	const perWriter = 200
	var wg sync.WaitGroup
	wg.Add(writers)
	for w := 0; w < writers; w++ {
		go func(id int) {
			defer wg.Done()
			for i := 0; i < perWriter; i++ {
				line := fmt.Sprintf("w%d-%d", id, i)
				if _, err := r.Write([]byte(line + "\n")); err != nil {
					t.Errorf("Write: %v", err)
					return
				}
			}
		}(w)
	}
	wg.Wait()
	got := r.Lines()
	if len(got) != 50 {
		t.Fatalf("len=%d, want exactly max %d", len(got), 50)
	}
}

func TestNewLogRingDefaultAndZeroMax(t *testing.T) {
	if r := newLogRing(0); r.max != 5000 {
		t.Fatalf("zero max -> %d, want 5000", r.max)
	}
	if r := newLogRing(-1); r.max != 5000 {
		t.Fatalf("negative max -> %d, want 5000", r.max)
	}
}
