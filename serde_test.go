package smithy

import (
	"errors"
	"testing"
)

type errorDeserializer struct {
	ShapeDeserializer
	err error
}

func (errorDeserializer) ReadList(*Schema) error { return nil }

func (d errorDeserializer) ReadListItem(*Schema) (bool, error) { return false, d.err }

func (errorDeserializer) ReadMap(*Schema) error { return nil }

func (d errorDeserializer) ReadMapKey(*Schema) (string, bool, error) { return "", false, d.err }

func TestReadList_ItemError(t *testing.T) {
	want := errors.New("unexpected end")
	err := ReadList(errorDeserializer{err: want}, nil, func() error { return nil })
	if !errors.Is(err, want) {
		t.Errorf("got %v, want %v", err, want)
	}
}

func TestReadMap_KeyError(t *testing.T) {
	want := errors.New("unexpected end")
	err := ReadMap(errorDeserializer{err: want}, nil, func(string) error { return nil })
	if !errors.Is(err, want) {
		t.Errorf("got %v, want %v", err, want)
	}
}
