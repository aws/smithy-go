package http

import (
	"reflect"
	"strings"
	"testing"
)

func TestSplitHeaderListValues(t *testing.T) {
	cases := map[string]struct {
		Values    []string
		Expect    []string
		ExpectErr string
	}{
		"no split": {
			Values: []string{
				"abc", "123", "hello",
			},
			Expect: []string{
				"abc", "123", "hello",
			},
		},
		"with split": {
			Values: []string{
				"a, b, c, 1, 2, 3",
			},
			Expect: []string{
				"a", "b", "c", "1", "2", "3",
			},
		},
		"mixed with split": {
			Values: []string{
				"abc", "1, 23", "hello,world",
			},
			Expect: []string{
				"abc", "1", "23", "hello", "world",
			},
		},
		"empty values": {
			Values: []string{
				"",
				", 1, 23, hello,world",
			},
			Expect: []string{
				"", "", "1", "23", "hello", "world",
			},
		},
		"quoted values": {
			Values: []string{
				`abc, 123, "abc,123", "456,efg"`,
			},
			Expect: []string{
				"abc",
				"123",
				"abc,123",
				"456,efg",
			},
		},
		"quoted escaped values": {
			Values: []string{
				`abc,123, "abc,123"   ,   "   \"abc , 123\"  " , "\\456,efg\\b"  ,`,
			},
			Expect: []string{
				"abc",
				"123",
				"abc,123",
				"   \"abc , 123\"  ",
				"\\456,efg\\b",
				"",
			},
		},
		"wrapping space": {
			Values: []string{
				`   abc,123, "abc,123"   ,   "   \"abc , 123\"  " , "\\456,efg\\b"  ,`,
			},
			Expect: []string{
				"abc",
				"123",
				"abc,123",
				"   \"abc , 123\"  ",
				"\\456,efg\\b",
				"",
			},
		},
		"trailing empty value": {
			Values: []string{
				`, , `,
			},
			Expect: []string{
				"", "", "",
			},
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			actual, err := SplitHeaderListValues(c.Values)
			if err != nil {
				t.Fatalf("expect no error, %v", err)
			}

			if !reflect.DeepEqual(c.Expect, actual) {
				t.Errorf("%v != %v", c.Expect, actual)
			}
		})
	}
}

func TestSplitHTTPDateTimestampHeaderListValues(t *testing.T) {
	cases := map[string]struct {
		Values    []string
		Expect    []string
		ExpectErr string
	}{
		"no split": {
			Values: []string{
				"Mon, 16 Dec 2019 23:48:18 GMT",
			},
			Expect: []string{
				"Mon, 16 Dec 2019 23:48:18 GMT",
			},
		},
		"with split": {
			Values: []string{
				"Mon, 16 Dec 2019 23:48:18 GMT, Tue, 17 Dec 2019 23:48:18 GMT",
			},
			Expect: []string{
				"Mon, 16 Dec 2019 23:48:18 GMT",
				"Tue, 17 Dec 2019 23:48:18 GMT",
			},
		},
		"mixed with split": {
			Values: []string{
				"Sun, 15 Dec 2019 23:48:18 GMT",
				"Mon, 16 Dec 2019 23:48:18 GMT, Tue, 17 Dec 2019 23:48:18 GMT",
				"Wed, 18 Dec 2019 23:48:18 GMT",
			},
			Expect: []string{
				"Sun, 15 Dec 2019 23:48:18 GMT",
				"Mon, 16 Dec 2019 23:48:18 GMT",
				"Tue, 17 Dec 2019 23:48:18 GMT",
				"Wed, 18 Dec 2019 23:48:18 GMT",
			},
		},
		"empty values": {
			Values: []string{
				"",
				"Mon, 16 Dec 2019 23:48:18 GMT, Tue, 17 Dec 2019 23:48:18 GMT",
				"Wed, 18 Dec 2019 23:48:18 GMT",
			},
			Expect: []string{
				"",
				"Mon, 16 Dec 2019 23:48:18 GMT",
				"Tue, 17 Dec 2019 23:48:18 GMT",
				"Wed, 18 Dec 2019 23:48:18 GMT",
			},
		},
		"bad format": {
			Values: []string{
				"Fri, 13 Dec 2019 23:48:18 GMT",
				"Mon, 16 Dec 2019 23:48:18 GMT, , Tue, 17 Dec 2019 23:48:18 GMT",
			},
			ExpectErr: "invalid timestamp",
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			actual, err := SplitHTTPDateTimestampHeaderListValues(c.Values)
			if len(c.ExpectErr) != 0 {
				if err == nil {
					t.Fatalf("expect error, got none")
				}
				if actual != nil {
					t.Errorf("unexpected partial result: %v", actual)
				}
				if e, a := c.ExpectErr, err.Error(); !strings.Contains(a, e) {
					t.Fatalf("expect error to contain %v, got %v", e, a)
				}
				return
			}
			if err != nil {
				t.Fatalf("expect no error, got %v", err)
			}

			if !reflect.DeepEqual(c.Expect, actual) {
				t.Errorf("%v != %v", c.Expect, actual)
			}
		})
	}
}

func TestSplitHeaderListValuesErrorDiscardsEarlierValues(t *testing.T) {
	got, err := SplitHeaderListValues([]string{"one", `two, "unfinished`})
	if err == nil || got != nil {
		t.Fatalf("expected nil and an error, got %v, %v", got, err)
	}
}

var benchmarkHeaderValues []string

func BenchmarkSplitHeaderListValues(b *testing.B) {
	for _, tc := range []struct {
		name   string
		values []string
	}{
		{"single", []string{"one"}},
		{"repeated", []string{"one", "two", "three", "four", "five", "six", "seven", "eight"}},
		{"combined", []string{"one, two, three, four, five, six, seven, eight"}},
		{"quoted", []string{`"one,two", three`, `four, "five,six"`}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			for b.Loop() {
				values, err := SplitHeaderListValues(tc.values)
				if err != nil {
					b.Fatal(err)
				}
				benchmarkHeaderValues = values
			}
		})
	}
}
