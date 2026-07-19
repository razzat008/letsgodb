package btree

import (
	"encoding/binary"
	"reflect"
	"testing"
)

func TestRoundTripLeaf(t *testing.T) {
	node := &Node{
		IsLeaf: true,
		Keys:   []string{"alice", "bob"},
		Values: []RowPointer{
			{PageNum: 1, Offset: 10},
			{PageNum: 1, Offset: 50},
		},
		NextLeaf: 0,
	}

	data, err := SerializeNode(node)
	if err != nil {
		t.Fatalf("SerializeNode failed: %v", err)
	}
	if len(data) != PageSize {
		t.Fatalf("expected %d bytes, got %d", PageSize, len(data))
	}

	got, err := DeserializeNode(data)
	if err != nil {
		t.Fatalf("DeserializeNode failed: %v", err)
	}

	if !reflect.DeepEqual(node, got) {
		t.Fatalf("round-trip mismatch:\n want: %+v\n got:  %+v", node, got)
	}
}

func TestRoundTripInternal(t *testing.T) {
	node := &Node{
		IsLeaf:   false,
		Keys:     []string{"m"},
		Children: []uint32{1, 2},
	}

	data, err := SerializeNode(node)
	if err != nil {
		t.Fatalf("SerializeNode failed: %v", err)
	}

	got, err := DeserializeNode(data)
	if err != nil {
		t.Fatalf("DeserializeNode failed: %v", err)
	}

	if !reflect.DeepEqual(node, got) {
		t.Fatalf("round-trip mismatch:\n want: %+v\n got:  %+v", node, got)
	}
}

func TestEmptyLeaf(t *testing.T) {
	node := &Node{
		IsLeaf:   true,
		Keys:     []string{},
		Values:   []RowPointer{},
		NextLeaf: 0,
	}

	data, err := SerializeNode(node)
	if err != nil {
		t.Fatalf("SerializeNode failed: %v", err)
	}

	got, err := DeserializeNode(data)
	if err != nil {
		t.Fatalf("DeserializeNode failed: %v", err)
	}

	if len(got.Keys) != 0 || len(got.Values) != 0 {
		t.Fatalf("expected empty node, got keys=%d values=%d", len(got.Keys), len(got.Values))
	}
}

func TestMaxCapacityLeaf(t *testing.T) {
	keys := make([]string, MaxKeysPerLeafNode)
	values := make([]RowPointer, MaxKeysPerLeafNode)
	for i := 0; i < MaxKeysPerLeafNode; i++ {
		keys[i] = string(rune('A' + (i % 26)))
		values[i] = RowPointer{PageNum: uint32(i), Offset: uint16(i)}
	}

	node := &Node{
		IsLeaf:   true,
		Keys:     keys,
		Values:   values,
		NextLeaf: 3,
	}

	data, err := SerializeNode(node)
	if err != nil {
		t.Fatalf("SerializeNode failed: %v", err)
	}

	got, err := DeserializeNode(data)
	if err != nil {
		t.Fatalf("DeserializeNode failed: %v", err)
	}

	if !reflect.DeepEqual(node, got) {
		t.Fatalf("max-capacity round-trip mismatch")
	}
}

func TestMaxCapacityInternal(t *testing.T) {
	keys := make([]string, MaxKeysPerInternalNode)
	children := make([]uint32, MaxKeysPerInternalNode+1)
	for i := 0; i < MaxKeysPerInternalNode; i++ {
		keys[i] = string(rune('A' + (i % 26)))
		children[i] = uint32(i)
	}
	children[MaxKeysPerInternalNode] = uint32(MaxKeysPerInternalNode)

	node := &Node{
		IsLeaf:   false,
		Keys:     keys,
		Children: children,
	}

	data, err := SerializeNode(node)
	if err != nil {
		t.Fatalf("SerializeNode failed: %v", err)
	}

	got, err := DeserializeNode(data)
	if err != nil {
		t.Fatalf("DeserializeNode failed: %v", err)
	}

	if !reflect.DeepEqual(node, got) {
		t.Fatalf("max-capacity round-trip mismatch")
	}
}

func TestDeserializeMalformed(t *testing.T) {
	tests := []struct {
		name string
		data []byte
	}{
		{"too short", make([]byte, 100)},
		{"wrong type", func() []byte { b := make([]byte, PageSize); b[0] = 99; return b }()},
		{"key exceeds MaxKeyLen", func() []byte {
			b := make([]byte, PageSize)
			b[0] = NodeTypeLeaf
			binary.LittleEndian.PutUint16(b[1:3], 1)
			binary.LittleEndian.PutUint16(b[3:5], MaxKeyLen+1)
			return b
		}()},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := DeserializeNode(tt.data)
			if err == nil {
				t.Errorf("expected error for malformed data (%s), got nil", tt.name)
			}
		})
	}
}

func TestLeafKeyCountExceedsMax(t *testing.T) {
	node := &Node{
		IsLeaf: true,
		Keys:   make([]string, MaxKeysPerLeafNode+1),
		Values: make([]RowPointer, MaxKeysPerLeafNode+1),
	}
	_, err := SerializeNode(node)
	if err == nil {
		t.Error("expected error for exceeding MaxKeysPerLeafNode")
	}
}

func TestLeafKeyValueMismatch(t *testing.T) {
	node := &Node{
		IsLeaf: true,
		Keys:   []string{"k"},
		Values: []RowPointer{},
	}
	_, err := SerializeNode(node)
	if err == nil {
		t.Error("expected error for key/value count mismatch")
	}
}
