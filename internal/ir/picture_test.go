package ir

import (
	"testing"

	"menata.app/internal/domain"
)

// A picture is drawn from a record's own file and from nothing else, and a record with no file draws none.
func TestPictureShowsOnlyARecordsFile(t *testing.T) {
	node := func(from, props map[string]string) domain.PageNode {
		return domain.PageNode{Kind: "static", Type: "picture", From: from, Props: props}
	}
	record := map[string]string{"filehref:fld_a": "/uploads/x.png", "file:fld_a": "x.png", "title": "/elsewhere.png"}
	from := map[string]string{"src": "filehref:fld_a", "text": "file:fld_a"}
	out, err := lowerNode(node(from, nil), Resolver{}, "p", record, nil)
	if err != nil || len(out) != 1 || out[0].Props["src"] != "/uploads/x.png" {
		t.Fatalf("out = %+v, err = %v", out, err)
	}
	if out, err = lowerNode(node(from, nil), Resolver{}, "p", map[string]string{"filehref:fld_a": "", "file:fld_a": ""}, nil); err != nil || len(out) != 0 {
		t.Errorf("a record with no file drew %+v, err %v", out, err)
	}
	for name, n := range map[string]domain.PageNode{
		"typed address":  node(map[string]string{"text": "file:fld_a"}, map[string]string{"src": "/x.png"}),
		"another role":   node(map[string]string{"src": "title", "text": "file:fld_a"}, nil),
		"nothing to say": node(map[string]string{"src": "filehref:fld_a"}, nil),
	} {
		if _, err := lowerNode(n, Resolver{}, "p", record, nil); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
