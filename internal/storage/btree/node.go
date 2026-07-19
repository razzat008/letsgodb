package btree

import (
	"encoding/binary"
	"fmt"
)

type RowPointer struct {
	PageNum uint32
	Offset  uint16
}

type Node struct {
	IsLeaf   bool
	Keys     []string
	Children []uint32
	Values   []RowPointer
	NextLeaf uint32
}

func SerializeNode(n *Node) ([]byte, error) {
	if n.IsLeaf {
		return serializeLeaf(n)
	}
	return serializeInternal(n)
}

func serializeLeaf(n *Node) ([]byte, error) {
	if len(n.Keys) > MaxKeysPerLeafNode {
		return nil, fmt.Errorf("leaf key count %d exceeds max %d", len(n.Keys), MaxKeysPerLeafNode)
	}
	if len(n.Keys) != len(n.Values) {
		return nil, fmt.Errorf("leaf keys (%d) and values (%d) count mismatch", len(n.Keys), len(n.Values))
	}

	buf := make([]byte, PageSize)
	pos := 0

	buf[pos] = NodeTypeLeaf
	pos++

	binary.LittleEndian.PutUint16(buf[pos:pos+2], uint16(len(n.Keys)))
	pos += 2

	for _, k := range n.Keys {
		if len(k) > MaxKeyLen {
			return nil, fmt.Errorf("key %q exceeds MaxKeyLen %d", k, MaxKeyLen)
		}
		binary.LittleEndian.PutUint16(buf[pos:pos+2], uint16(len(k)))
		pos += 2
		copy(buf[pos:], k)
		pos += len(k)
	}

	for _, v := range n.Values {
		binary.LittleEndian.PutUint32(buf[pos:pos+4], v.PageNum)
		pos += 4
		binary.LittleEndian.PutUint16(buf[pos:pos+2], v.Offset)
		pos += 2
	}

	binary.LittleEndian.PutUint32(buf[pos:pos+4], n.NextLeaf)

	return buf, nil
}

func serializeInternal(n *Node) ([]byte, error) {
	if len(n.Keys) > MaxKeysPerInternalNode {
		return nil, fmt.Errorf("internal key count %d exceeds max %d", len(n.Keys), MaxKeysPerInternalNode)
	}
	if len(n.Children) != len(n.Keys)+1 {
		return nil, fmt.Errorf("internal children (%d) != keys+1 (%d)", len(n.Children), len(n.Keys)+1)
	}

	buf := make([]byte, PageSize)
	pos := 0

	buf[pos] = NodeTypeInternal
	pos++

	binary.LittleEndian.PutUint16(buf[pos:pos+2], uint16(len(n.Keys)))
	pos += 2

	for _, k := range n.Keys {
		if len(k) > MaxKeyLen {
			return nil, fmt.Errorf("key %q exceeds MaxKeyLen %d", k, MaxKeyLen)
		}
		binary.LittleEndian.PutUint16(buf[pos:pos+2], uint16(len(k)))
		pos += 2
		copy(buf[pos:], k)
		pos += len(k)
	}

	for _, c := range n.Children {
		binary.LittleEndian.PutUint32(buf[pos:pos+4], c)
		pos += 4
	}

	return buf, nil
}

func DeserializeNode(data []byte) (*Node, error) {
	if len(data) < PageSize {
		return nil, fmt.Errorf("data too short: %d bytes, expected %d", len(data), PageSize)
	}
	if len(data) != PageSize {
		return nil, fmt.Errorf("unexpected data length: %d, expected %d", len(data), PageSize)
	}

	nodeType := data[0]
	if nodeType != NodeTypeLeaf && nodeType != NodeTypeInternal {
		return nil, fmt.Errorf("unknown node type: %d", nodeType)
	}

	keyCount := int(binary.LittleEndian.Uint16(data[1:3]))
	pos := 3

	keys := make([]string, keyCount)
	for i := 0; i < keyCount; i++ {
		if pos+2 > len(data) {
			return nil, fmt.Errorf("unexpected EOF while reading key %d length", i)
		}
		keyLen := int(binary.LittleEndian.Uint16(data[pos : pos+2]))
		pos += 2
		if keyLen > MaxKeyLen {
			return nil, fmt.Errorf("key %d length %d exceeds MaxKeyLen %d", i, keyLen, MaxKeyLen)
		}
		if pos+keyLen > len(data) {
			return nil, fmt.Errorf("unexpected EOF while reading key %d data", i)
		}
		keys[i] = string(data[pos : pos+keyLen])
		pos += keyLen
	}

	if nodeType == NodeTypeLeaf {
		values := make([]RowPointer, keyCount)
		for i := 0; i < keyCount; i++ {
			if pos+6 > len(data) {
				return nil, fmt.Errorf("unexpected EOF while reading value %d", i)
			}
			values[i] = RowPointer{
				PageNum: binary.LittleEndian.Uint32(data[pos : pos+4]),
				Offset:  binary.LittleEndian.Uint16(data[pos+4 : pos+6]),
			}
			pos += 6
		}

		var nextLeaf uint32
		if pos+4 <= len(data) {
			nextLeaf = binary.LittleEndian.Uint32(data[pos : pos+4])
		}

		return &Node{
			IsLeaf:   true,
			Keys:     keys,
			Values:   values,
			NextLeaf: nextLeaf,
		}, nil
	}

	children := make([]uint32, keyCount+1)
	for i := 0; i < keyCount+1; i++ {
		if pos+4 > len(data) {
			return nil, fmt.Errorf("unexpected EOF while reading child %d", i)
		}
		children[i] = binary.LittleEndian.Uint32(data[pos : pos+4])
		pos += 4
	}

	return &Node{
		IsLeaf:   false,
		Keys:     keys,
		Children: children,
	}, nil
}
