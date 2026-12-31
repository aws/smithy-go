package serde

import (
	"testing"
	"unsafe"
)

func TestStringArena_SmallCapacityUsesBlock(t *testing.T) {
	var a StringArena
	a.Reset(MinArenaSize)
	first := a.String([]byte("first"))
	second := a.String([]byte("second"))

	gap := uintptr(unsafe.Pointer(unsafe.StringData(second))) - uintptr(unsafe.Pointer(unsafe.StringData(first)))
	if gap != uintptr(len(first)) {
		t.Errorf("strings not in one block at cap %d: gap %d", MinArenaSize, gap)
	}
	if cap(a.buf) != MinArenaSize {
		t.Errorf("block cap = %d, want %d", cap(a.buf), MinArenaSize)
	}
}

func BenchmarkStringArena_Small(b *testing.B) {
	strs := make([][]byte, 80)
	for i := range strs {
		strs[i] = []byte("value-0123")[:4+i%7]
	}
	b.ReportAllocs()
	var a StringArena
	for i := 0; i < b.N; i++ {
		a.Reset(500)
		for _, s := range strs {
			_ = a.String(s)
		}
	}
}
