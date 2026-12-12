package orderedjson

import (
	"encoding/json"
	"testing"
)

func TestDecodeEncodeCompact(t *testing.T) {
	o, err := Decode([]byte(` {"b": 1, "a": {"x": [1, 2]}, "c": "<&>"} `))
	if err != nil {
		t.Fatal(err)
	}
	got := string(Encode(o, ""))
	want := `{"b":1,"a":{"x":[1,2]},"c":"<&>"}`
	if got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestEncodeIndent(t *testing.T) {
	o, _ := Decode([]byte(`{"a":1,"b":{"x":[1,2],"e":{}},"c":[]}`))
	got := string(Encode(o, "  "))
	want := "{\n  \"a\": 1,\n  \"b\": {\n    \"x\": [\n      1,\n      2\n    ],\n    \"e\": {}\n  },\n  \"c\": []\n}"
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestEmptyObject(t *testing.T) {
	o, err := Decode([]byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(Encode(o, "  ")) != "{}" || string(Encode(o, "")) != "{}" {
		t.Fatal("empty object")
	}
}

func TestGetSetRename(t *testing.T) {
	o, _ := Decode([]byte(`{"a":1,"b":2,"c":3}`))
	if v, ok := o.Get("b"); !ok || string(v) != "2" {
		t.Fatal("get")
	}
	if _, ok := o.Get("z"); ok {
		t.Fatal("get missing")
	}
	o.Set("b", json.RawMessage(`22`))
	o.Set("d", json.RawMessage(`4`))
	if err := o.RenameKey("a", "A"); err != nil {
		t.Fatal(err)
	}
	if err := o.RenameKey("A", "c"); err == nil {
		t.Fatal("want error: new exists")
	}
	if err := o.RenameKey("nope", "q"); err == nil {
		t.Fatal("want error: old missing")
	}
	if got := string(Encode(o, "")); got != `{"A":1,"b":22,"c":3,"d":4}` {
		t.Fatal(got)
	}
}

func TestDecodeErrors(t *testing.T) {
	for _, s := range []string{``, `[1]`, `{"a":`, `{"a":1} x`, `nope`} {
		if _, err := Decode([]byte(s)); err == nil {
			t.Errorf("want error for %q", s)
		}
	}
}

func TestDuplicateKeysCollapse(t *testing.T) {
	o, err := Decode([]byte(`{"a":1,"b":2,"a":3}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(Encode(o, "")); got != `{"a":3,"b":2}` {
		t.Fatal(got)
	}
}
