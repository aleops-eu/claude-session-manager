// Package orderedjson decodes and encodes a JSON object while preserving key
// order. Values stay as json.RawMessage so unknown content round-trips.
package orderedjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Object is a JSON object with stable key order and no duplicate keys.
type Object struct {
	keys []string
	vals map[string]json.RawMessage
}

// Decode parses a single top-level JSON object.
func Decode(data []byte) (Object, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return Object{}, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return Object{}, errors.New("orderedjson: not a JSON object")
	}
	o := Object{vals: map[string]json.RawMessage{}}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return Object{}, err
		}
		key, ok := kt.(string)
		if !ok {
			return Object{}, errors.New("orderedjson: non-string key")
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return Object{}, err
		}
		o.Set(key, append(json.RawMessage(nil), raw...))
	}
	if _, err := dec.Token(); err != nil { // closing '}'
		return Object{}, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return Object{}, errors.New("orderedjson: trailing data")
	}
	return o, nil
}

// Get returns the raw value for key.
func (o Object) Get(key string) (json.RawMessage, bool) {
	v, ok := o.vals[key]
	return v, ok
}

// Set replaces the value of an existing key in place, or appends a new key.
func (o *Object) Set(key string, v json.RawMessage) {
	if o.vals == nil {
		o.vals = map[string]json.RawMessage{}
	}
	if _, ok := o.vals[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.vals[key] = v
}

// RenameKey renames old to new keeping its position.
func (o *Object) RenameKey(old, new string) error {
	if _, ok := o.vals[old]; !ok {
		return fmt.Errorf("orderedjson: key %q not found", old)
	}
	if _, ok := o.vals[new]; ok {
		return fmt.Errorf("orderedjson: key %q already exists", new)
	}
	for i, k := range o.keys {
		if k == old {
			o.keys[i] = new
		}
	}
	o.vals[new] = o.vals[old]
	delete(o.vals, old)
	return nil
}

func encodeString(s string) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return bytes.TrimRight(b.Bytes(), "\n")
}

// Encode serialises o. indent=="" gives a compact single line; otherwise the
// output is pretty-printed like JSON.stringify(v, null, indent).
func Encode(o Object, indent string) []byte {
	if len(o.keys) == 0 {
		return []byte("{}")
	}
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range o.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		if indent != "" {
			b.WriteString("\n" + indent)
		}
		b.Write(encodeString(k))
		b.WriteByte(':')
		if indent != "" {
			b.WriteByte(' ')
		}
		var vb bytes.Buffer
		var err error
		if indent == "" {
			err = json.Compact(&vb, o.vals[k])
		} else {
			err = json.Indent(&vb, o.vals[k], indent, indent)
		}
		if err != nil {
			vb.Reset()
			vb.Write(o.vals[k])
		}
		b.Write(vb.Bytes())
	}
	if indent != "" {
		b.WriteByte('\n')
	}
	b.WriteByte('}')
	return b.Bytes()
}
