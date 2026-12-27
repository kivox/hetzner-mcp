package server

import (
	"reflect"
	"strings"
	"testing"
)

func TestScanWriteCeiling(t *testing.T) {
	const prefix = `{"server":{"id":7,"nested":{"id":8,"to\u006ben":"a\"b"},"padding":"`
	got, complete := scanWrite(strings.NewReader(prefix+`more"},"key":"late"}`), int64(len(prefix)))
	want := map[string]any{"server": map[string]any{"id": float64(7), "nested": map[string]any{"token": "a\"b"}}}
	if complete || !reflect.DeepEqual(got, want) {
		t.Fatal("expected only completed credentials and top-level resource ids")
	}
}
