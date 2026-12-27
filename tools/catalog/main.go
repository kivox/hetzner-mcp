// Command catalog rebuilds the embedded operation index.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/hetznercloud/hcloud-go/v2/hcloud"
	"github.com/kivox/hetzner-mcp/internal/catalog"
)

func main() {
	cloud := flag.String("cloud", "https://docs.hetzner.cloud/cloud.spec.json", "Cloud spec URL or file")
	other := flag.String("hetzner", "https://docs.hetzner.cloud/hetzner.spec.json", "Hetzner spec URL or file")
	flag.Parse()
	var ops []catalog.Operation
	seen := map[string]bool{}
	for _, source := range []struct{ path, base string }{{*cloud, hcloud.Endpoint}, {*other, hcloud.HetznerEndpoint}} {
		part, err := readSpec(source.path, source.base)
		if err != nil {
			log.Fatal(err)
		}
		for _, op := range part {
			key := op.Method + " " + op.Path
			if seen[key] {
				log.Fatal("ambiguous operation ", key)
			}
			seen[key] = true
			ops = append(ops, op)
		}
	}
	var b strings.Builder
	b.WriteString("[\n")
	for i, op := range ops {
		if i > 0 {
			b.WriteString(",\n")
		}
		data, err := json.Marshal(op)
		if err != nil {
			log.Fatal(err)
		}
		b.Write(data)
	}
	b.WriteString("\n]\n")
	if err := os.WriteFile("internal/catalog/operations.json", []byte(b.String()), 0644); err != nil {
		log.Fatal(err)
	}
}

func readSpec(path, base string) ([]catalog.Operation, error) {
	var r io.ReadCloser
	if strings.HasPrefix(path, "https://") || strings.HasPrefix(path, "http://") {
		resp, err := (&http.Client{Timeout: 60 * time.Second}).Get(path)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return nil, fmt.Errorf("%s: %s", path, resp.Status)
		}
		r = resp.Body
	} else {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		r = f
	}
	var spec struct {
		Paths map[string]map[string]json.RawMessage
	}
	if err := json.NewDecoder(r).Decode(&spec); err != nil {
		return nil, err
	}
	var ops []catalog.Operation
	for p, item := range spec.Paths {
		for method, data := range item {
			switch method {
			case "get", "put", "post", "delete", "patch", "head", "options", "trace":
			default:
				continue
			}
			var o struct {
				OperationID, Summary string
				Tags                 []string
			}
			if err := json.Unmarshal(data, &o); err != nil {
				return nil, err
			}
			if len(o.Tags) == 0 || o.OperationID == "" {
				return nil, fmt.Errorf("missing metadata for %s %s", method, p)
			}
			ops = append(ops, catalog.Operation{BaseURL: base, Path: p, Method: strings.ToUpper(method), Tag: o.Tags[0], Operation: o.OperationID, Summary: o.Summary})
		}
	}
	if len(ops) == 0 {
		return nil, fmt.Errorf("no operations in %s", path)
	}
	slices.SortFunc(ops, func(a, b catalog.Operation) int {
		if a.Path == b.Path {
			return strings.Compare(a.Method, b.Method)
		}
		return strings.Compare(a.Path, b.Path)
	})
	return ops, nil
}
