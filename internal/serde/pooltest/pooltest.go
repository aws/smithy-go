// Package pooltest holds the checks shared by the tests of pooled shape
// serializers and deserializers.
//
// A pooled object is handed back to a [sync.Pool] by Close and handed out again
// by the next constructor call, so a bug that lets two uses share state shows
// up as one payload's bytes or values changing underneath its owner. The checks
// here catch that by keeping every result around while the pool churns, then
// comparing each one with what a never pooled object produced for the same
// input. Run them with -race as well, which catches the same sharing between
// goroutines directly.
package pooltest

import (
	"bytes"
	"fmt"
	"runtime"
	"sync"
	"testing"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/prelude"
)

// Serializer is a pooled shape serializer.
type Serializer interface {
	smithy.ShapeSerializer
	Close()
}

// Deserializer is a pooled shape deserializer.
type Deserializer interface {
	smithy.ShapeDeserializer
	Close()
}

var (
	structSchema = smithy.NewSchema(smithy.ShapeID{Namespace: "pooltest", Name: "Shape"}, smithy.ShapeTypeStructure, 4)
	tagsSchema   = smithy.NewSchema(smithy.ShapeID{Namespace: "pooltest", Name: "Tags"}, smithy.ShapeTypeList, 1)

	idMember   = structSchema.AddMember("id", prelude.String)
	nMember    = structSchema.AddMember("n", prelude.Integer)
	dataMember = structSchema.AddMember("data", prelude.Blob)
	tagsMember = structSchema.AddMember("tags", tagsSchema)
)

func init() {
	tagsSchema.AddMember("member", prelude.String)
}

// Input is the value that the checks serialize and deserialize.
type Input struct {
	ID   string
	N    int32
	Data []byte
	Tags []string
}

// Equal reports whether a and b hold the same values. Nil and empty slices are
// equal.
func (a Input) Equal(b Input) bool {
	if a.ID != b.ID || a.N != b.N || !bytes.Equal(a.Data, b.Data) || len(a.Tags) != len(b.Tags) {
		return false
	}
	for i := range a.Tags {
		if a.Tags[i] != b.Tags[i] {
			return false
		}
	}
	return true
}

// blobSizes are the blob lengths that MakeInput cycles through. The last one
// is larger than the 64KB that a pooled serializer will keep, so its buffer
// takes the path where it is not returned to the pool.
var blobSizes = []int{0, 17, 1500, 9000, 70000}

// MakeInput returns an input that is distinct for each g and i, with a size
// that varies with them.
func MakeInput(g, i int) Input {
	data := make([]byte, blobSizes[(g+i)%len(blobSizes)])
	for k := range data {
		data[k] = byte(g*31 + i*7 + k)
	}

	tags := make([]string, (g+i)%4)
	for j := range tags {
		tags[j] = fmt.Sprintf("tag-%d-%d-%d", g, i, j)
	}

	return Input{
		// the escapes make the deserializers use their scratch buffers
		ID:   fmt.Sprintf("id-%d-%d \"quoted\" back\\slash\nnewline \u00e9", g, i),
		N:    int32(g*1000 + i),
		Data: data,
		Tags: tags,
	}
}

// Write serializes in with s.
func Write(s smithy.ShapeSerializer, in Input) {
	s.WriteStruct(structSchema)
	s.WriteString(idMember, in.ID)
	s.WriteInt32(nMember, in.N)
	s.WriteBlob(dataMember, in.Data)
	s.WriteList(tagsMember)
	for _, tag := range in.Tags {
		s.WriteString(tagsMember.ListMember(), tag)
	}
	s.CloseList()
	s.CloseStruct()
}

// Read deserializes the value that Write produced.
func Read(d smithy.ShapeDeserializer) (Input, error) {
	var v Input
	err := smithy.ReadStruct(d, structSchema, func(m *smithy.Schema) error {
		switch m.MemberName() {
		case "id":
			return d.ReadString(m, &v.ID)
		case "n":
			return d.ReadInt32(m, &v.N)
		case "data":
			return d.ReadBlob(m, &v.Data)
		case "tags":
			return smithy.ReadList(d, m, func() error {
				var tag string
				if err := d.ReadString(m.ListMember(), &tag); err != nil {
					return err
				}
				v.Tags = append(v.Tags, tag)
				return nil
			})
		}
		return nil
	})
	return v, err
}

const (
	goroutines = 8
	iterations = 40
)

// reference serializes in with an object that is never closed, so it is never
// pooled. The caller must have drained the pool, so that newSer builds a new
// object rather than reusing one.
func reference(newSer func() Serializer, in Input) []byte {
	s := newSer()
	Write(s, in)
	return append([]byte(nil), s.Bytes()...)
}

// drain empties sync.Pools: objects survive one garbage collection in the
// victim cache and are dropped by the second.
func drain() {
	runtime.GC()
	runtime.GC()
}

func references(newSer func() Serializer) map[[2]int][]byte {
	drain()
	want := make(map[[2]int][]byte, goroutines*iterations)
	for g := 0; g < goroutines; g++ {
		for i := 0; i < iterations; i++ {
			want[[2]int{g, i}] = reference(newSer, MakeInput(g, i))
		}
	}
	return want
}

type retained struct {
	g, i int
	out  []byte
}

// RunSerializer checks that the bytes a serializer returns stay intact after
// it is closed and the pool is used again, both in sequence and from many
// goroutines at once.
func RunSerializer(t *testing.T, newSer func() Serializer) {
	want := references(newSer)

	verify := func(t *testing.T, kept []retained) {
		t.Helper()
		for _, r := range kept {
			if !bytes.Equal(r.out, want[[2]int{r.g, r.i}]) {
				t.Errorf("output for input (%d, %d) changed after Close: serializers share a buffer", r.g, r.i)
			}
		}
	}

	serialize := func(g, i int, yield bool) retained {
		s := newSer()
		Write(s, MakeInput(g, i))
		if yield {
			runtime.Gosched()
		}
		out := s.Bytes()
		s.Close()
		return retained{g: g, i: i, out: out}
	}

	t.Run("sequential", func(t *testing.T) {
		var kept []retained
		for i := 0; i < iterations; i++ {
			r := serialize(0, i, false)
			if !bytes.Equal(r.out, want[[2]int{0, i}]) {
				t.Errorf("output for input (0, %d) differs from an unpooled serializer's", i)
			}
			kept = append(kept, r)
		}
		verify(t, kept)
	})

	t.Run("concurrent", func(t *testing.T) {
		keptBy := make([][]retained, goroutines)
		var wg sync.WaitGroup
		for g := 0; g < goroutines; g++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := 0; i < iterations; i++ {
					r := serialize(g, i, i%3 == 0)
					if !bytes.Equal(r.out, want[[2]int{g, i}]) {
						t.Errorf("output for input (%d, %d) differs from an unpooled serializer's", g, i)
					}
					keptBy[g] = append(keptBy[g], r)
				}
			}()
		}
		wg.Wait()

		for _, kept := range keptBy {
			verify(t, kept)
		}
	})

	t.Run("oversized buffer", func(t *testing.T) {
		// 200KB is well past what a pooled serializer retains, so its buffer is
		// not reused, and Bytes may hand it over without a copy
		big := Input{ID: "big", N: 1, Data: bytes.Repeat([]byte{0xAB}, 200<<10)}

		drain()
		wantBig := reference(newSer, big)

		s := newSer()
		Write(s, big)
		out := s.Bytes()
		s.Close()

		var kept []retained
		for i := 0; i < iterations; i++ {
			kept = append(kept, serialize(1, i, false))
		}
		if !bytes.Equal(out, wantBig) {
			t.Error("oversized output changed after Close and further use of the pool")
		}
		verify(t, kept)
	})
}

// RunDeserializer checks that the values a deserializer returns stay intact
// after it is closed and the pool is used again, and that they do not alias the
// payload, which the caller is free to reuse.
func RunDeserializer(t *testing.T, newSer func() Serializer, newDeser func(payload []byte) Deserializer) {
	drain()
	payloads := make(map[[2]int][]byte, goroutines*iterations)
	for g := 0; g < goroutines; g++ {
		for i := 0; i < iterations; i++ {
			payloads[[2]int{g, i}] = reference(newSer, MakeInput(g, i))
		}
	}

	type result struct {
		g, i int
		v    Input
	}

	deserialize := func(g, i int, yield bool) (result, error) {
		// the payload belongs to the caller, who overwrites it once done
		payload := append([]byte(nil), payloads[[2]int{g, i}]...)

		d := newDeser(payload)
		v, err := Read(d)
		if yield {
			runtime.Gosched()
		}
		d.Close()

		for k := range payload {
			payload[k] = 0xAA
		}
		return result{g: g, i: i, v: v}, err
	}

	verify := func(t *testing.T, kept []result) {
		t.Helper()
		for _, r := range kept {
			if !r.v.Equal(MakeInput(r.g, r.i)) {
				t.Errorf("value for input (%d, %d) changed after Close: deserializers share memory, or alias the payload", r.g, r.i)
			}
		}
	}

	t.Run("sequential", func(t *testing.T) {
		var kept []result
		for i := 0; i < iterations; i++ {
			r, err := deserialize(0, i, false)
			if err != nil {
				t.Fatalf("input (0, %d): %v", i, err)
			}
			kept = append(kept, r)
		}
		verify(t, kept)
	})

	t.Run("concurrent", func(t *testing.T) {
		keptBy := make([][]result, goroutines)
		var wg sync.WaitGroup
		for g := 0; g < goroutines; g++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := 0; i < iterations; i++ {
					r, err := deserialize(g, i, i%3 == 0)
					if err != nil {
						t.Errorf("input (%d, %d): %v", g, i, err)
						return
					}
					keptBy[g] = append(keptBy[g], r)
				}
			}()
		}
		wg.Wait()

		for _, kept := range keptBy {
			verify(t, kept)
		}
	})
}
