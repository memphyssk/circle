package workspace

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestSnapshotRoundTrip(t *testing.T) {
	raw := []byte(`{"id":"9876543210987654321","result":{"Live":true,"Feed":"` + string(bytes.Repeat([]byte("An ordinary feed row "), 10000)) + `"}}`)
	compressed, err := packSnapshot(raw)
	if err != nil || len(compressed)*4 >= len(raw)*3 {
		t.Fatal("snapshot compression", err)
	}
	wire, err := json.Marshal(compressed)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := unpackSnapshot(wire)
	if err != nil || !bytes.Equal(raw, restored) {
		t.Fatal("changed snapshot")
	}
	broken, _ := json.Marshal(compressed[:len(compressed)-1])
	if _, err := unpackSnapshot(broken); err == nil {
		t.Fatal("accepted truncated data")
	}
	if _, err := unpackSnapshot([]byte("false")); err == nil {
		t.Fatal("accepted invalid framing")
	}
}
