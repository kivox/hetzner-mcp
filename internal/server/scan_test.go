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

// An empty object inside a kept value must not abort the scan: the sibling
// credential still has to be kept (reviewer finding on scan.go).
func TestScanWriteEmptyContainerKeepsSibling(t *testing.T) {
	padding := `"padding":"` + strings.Repeat("a", 9<<20) + `"`
	body := `{` + padding + `,"token":{"labels":{}},"root_password":"once"}`
	got, complete := scanWrite(strings.NewReader(body), maxScanBytes)
	if !complete {
		t.Fatal("scan must complete past an empty container")
	}
	obj, ok := got.(map[string]any)
	if !ok {
		t.Fatalf("expected object, got %T", got)
	}
	if obj["root_password"] != "once" {
		t.Fatalf("root_password lost: %v", obj)
	}
}
