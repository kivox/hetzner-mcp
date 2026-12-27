package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestReadSpec(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("unexpected authentication")
		}
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		io.WriteString(w, `{"paths":{"/z":{"get":{"operationId":"last","tags":["Z"]}},"/a":{"parameters":[],"post":{"operationId":"first","tags":["A"]}}}}`)
	}))
	defer s.Close()
	ops, err := readSpec(s.URL, "base")
	if err != nil || len(ops) != 2 || ops[0].Operation != "first" || ops[1].BaseURL != "base" || ops[0].Method != "POST" {
		t.Fatal(ops, err)
	}
	if _, err := readSpec(s.URL+"/missing", "base"); err == nil {
		t.Fatal("accepted 404")
	}
}
