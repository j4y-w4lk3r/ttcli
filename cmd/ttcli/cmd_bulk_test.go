package main

import (
	"reflect"
	"testing"
)

func TestBulkRefs(t *testing.T) {
	if refs, list, ok := bulkRefs([]string{"3", "[5]", "7", "-p", "uni"}); !ok || list != "uni" || len(refs) != 3 {
		t.Fatalf("got %v %q %v", refs, list, ok)
	}
	for _, a := range [][]string{{"read", "papers"}, {"school", "0123456789abcdef01234567x"}, {}} {
		if _, _, ok := bulkRefs(a); ok {
			t.Fatalf("%v should not be bulk", a)
		}
	}
}

func TestPlaceInOrder(t *testing.T) {
	ids := []string{"a", "b", "c", "d"}
	cases := []struct {
		id, where, other string
		want             []string
	}{
		{"d", "--first", "", []string{"d", "a", "b", "c"}},
		{"a", "--last", "", []string{"b", "c", "d", "a"}},
		{"a", "--after", "c", []string{"b", "c", "a", "d"}},
		{"d", "--before", "b", []string{"a", "d", "b", "c"}},
	}
	for _, c := range cases {
		got, err := placeInOrder(append([]string{}, ids...), c.id, c.where, c.other)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Fatalf("%+v: got %v %v", c, got, err)
		}
	}
	if _, err := placeInOrder(ids, "a", "--after", "zz"); err == nil {
		t.Fatal("unknown other: want an error")
	}
}

func TestReorderValues(t *testing.T) {
	if got := reorderValues([]int64{30, 10, 20}); !reflect.DeepEqual(got, []int64{10, 20, 30}) {
		t.Fatalf("distinct: %v", got)
	}
	got := reorderValues([]int64{5, 5, 5})
	if got[0] >= got[1] || got[1] >= got[2] {
		t.Fatalf("ties must spread: %v", got)
	}
}
