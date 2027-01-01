package serde

import (
	"strings"
	"testing"
)

func TestStringArena_EnsureStartsBlock(t *testing.T) {
	var a StringArena
	a.Reset(MinArenaSize)

	fill := strings.Repeat("f", MinArenaSize-2)
	a.Ensure(len(fill), 100)
	first := a.String([]byte(fill))
	firstBlock := a.buf

	src := []byte("next")
	a.Ensure(len(src), 10)
	second := a.String(src)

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

func TestStringArena_EnsureCapsBlock(t *testing.T) {
	var a StringArena
	a.Reset(MinArenaSize)
	_ = a.String([]byte(strings.Repeat("f", MinArenaSize)))

	a.Ensure(1, 1<<20)
	if cap(a.buf) != MinArenaSize {
		t.Errorf("new block cap = %d, want %d", cap(a.buf), MinArenaSize)
	}
}

func TestStringArena_EnsureNoBlock(t *testing.T) {
	var a StringArena
	a.Reset(MinArenaSize - 1)
	a.Ensure(4, 100)
	if a.buf != nil {
		t.Error("block started below MinArenaSize")
	}

	a.Reset(MinArenaSize)
	_ = a.String([]byte("first"))
	block := a.buf
	a.Ensure(MinArenaSize+1, 100) // larger than any block, String allocates it
	if len(a.buf) != len(block) || &a.buf[0] != &block[0] {
		t.Error("block replaced for a string that cannot fit in one")
	}
}
