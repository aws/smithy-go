package serde

import (
	"strings"
	"testing"
)

func TestStringArena_StringNStartsBlock(t *testing.T) {
	var a StringArena
	a.Reset(MinArenaSize)

	fill := strings.Repeat("f", MinArenaSize-2)
	first := a.StringN([]byte(fill), 100)
	firstBlock := a.buf

	src := []byte("next")
	second := a.StringN(src, 10)

	if cap(a.buf) != len(src)+10 {
		t.Errorf("new block cap = %d, want %d", cap(a.buf), len(src)+10)
	}
	if &a.buf[0] == &firstBlock[0] {
		t.Fatal("no new block was started")
	}
	if len(firstBlock) != len(fill) {
		t.Errorf("full block was written to: len %d, want %d", len(firstBlock), len(fill))
	}

	copy(src, "XXXX")
	if first != fill || second != "next" {
		t.Errorf("got %q, %q", first, second)
	}
}

func TestStringArena_StringNFirstBlockBoundedByRest(t *testing.T) {
	var a StringArena
	a.Reset(MaxArenaSize)
	if s := a.StringN([]byte("abc"), 5); s != "abc" {
		t.Errorf("got %q", s)
	}
	if cap(a.buf) != 8 {
		t.Errorf("first block cap = %d, want 8", cap(a.buf))
	}
}

func TestStringArena_StringNCapsBlock(t *testing.T) {
	var a StringArena
	a.Reset(MinArenaSize)
	_ = a.StringN([]byte(strings.Repeat("f", MinArenaSize)), 0)

	_ = a.StringN([]byte("x"), 1<<20)
	if cap(a.buf) != MinArenaSize {
		t.Errorf("new block cap = %d, want %d", cap(a.buf), MinArenaSize)
	}
}

func TestStringArena_StringNNoBlock(t *testing.T) {
	var a StringArena
	a.Reset(MinArenaSize - 1)
	if s := a.StringN([]byte("abcd"), 100); s != "abcd" {
		t.Errorf("got %q", s)
	}
	if a.buf != nil {
		t.Error("block started below MinArenaSize")
	}

	a.Reset(MinArenaSize)
	_ = a.StringN([]byte("first"), 0)
	block := a.buf
	big := strings.Repeat("b", MinArenaSize+1)
	if s := a.StringN([]byte(big), 100); s != big {
		t.Error("wrong value for a string larger than a block")
	}
	if len(a.buf) != len(block) || &a.buf[0] != &block[0] {
		t.Error("block replaced for a string that cannot fit in one")
	}
}

func TestStringArena_StringNBudget(t *testing.T) {
	var a StringArena
	a.Reset(MaxArenaSize)

	s := []byte(strings.Repeat("s", 64))
	var blocks, spent int
	var last *byte
	for i := 0; i < 4*MaxArenaBudget/len(s); i++ {
		if got := a.StringN(s, 1<<20); got != string(s) {
			t.Fatalf("got %q", got)
		}
		if p := &a.buf[0]; p != last {
			blocks++
			spent += cap(a.buf)
			last = p
		}
	}
	if spent > MaxArenaBudget {
		t.Errorf("blocks hold %d bytes, want at most %d", spent, MaxArenaBudget)
	}
	if want := MaxArenaBudget / MaxArenaSize; blocks != want {
		t.Errorf("started %d blocks, want %d", blocks, want)
	}

	a.Reset(MaxArenaSize)
	_ = a.StringN(s, 1<<20)
	if cap(a.buf) != MaxArenaSize {
		t.Errorf("Reset did not restore the budget: block cap %d", cap(a.buf))
	}
}

func TestStringArena_StringNLargeStringNoNewBlock(t *testing.T) {
	var a StringArena
	a.Reset(MaxArenaSize)
	_ = a.StringN([]byte(strings.Repeat("f", MaxArenaSize-10)), 1<<20)
	block := a.buf

	big := strings.Repeat("b", MaxArenaSize/4+1)
	if s := a.StringN([]byte(big), 1<<20); s != big {
		t.Fatal("wrong value for a large string")
	}
	if &a.buf[0] != &block[0] || len(a.buf) != len(block) {
		t.Error("new block started for a string over a quarter block")
	}

	quarter := big[:MaxArenaSize/4]
	if s := a.StringN([]byte(quarter), 1<<20); s != quarter {
		t.Fatal("wrong value for a quarter-block string")
	}
	if &a.buf[0] == &block[0] {
		t.Error("no new block for a string of a quarter block")
	}
}

func TestStringArena_StringNEmpty(t *testing.T) {
	var a StringArena
	a.Reset(MinArenaSize)
	if s := a.StringN(nil, 100); s != "" || a.buf != nil {
		t.Errorf("empty string on a new arena: %q, block %v", s, a.buf != nil)
	}

	_ = a.StringN([]byte(strings.Repeat("f", MinArenaSize)), 100)
	block := a.buf
	if s := a.StringN([]byte{}, 100); s != "" || &a.buf[0] != &block[0] {
		t.Errorf("empty string on a full block: %q", s)
	}
}
