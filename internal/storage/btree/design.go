package btree

const (
	MaxKeyLen         = 64
	PageSize          = 4096
	NodeTypeLeaf      = byte(0)
	NodeTypeInternal  = byte(1)
)

// Byte-budget math for MaxKeysPerLeafNode:
//   Fixed overhead: 1 (type) + 2 (keyCount) + 4 (NextLeaf) = 7 bytes
//   Per entry: 2 (keyLen) + MaxKeyLen (64) + 4 (pageNum) + 2 (offset) = 72 bytes
//   Available: 4096 - 7 = 4089
//   MaxKeysPerLeafNode = 4089 / 72 = 56
//   Verify: 7 + 56*72 = 7 + 4032 = 4039 ≤ 4096 ✓
const MaxKeysPerLeafNode = 56

// Byte-budget math for MaxKeysPerInternalNode:
//   Fixed overhead: 1 (type) + 2 (keyCount) = 3 bytes
//   Per key: 2 (keyLen) + MaxKeyLen (64) = 66 bytes
//   Per child (N+1): 4 bytes each
//   Total = 3 + 66*N + 4*(N+1) = 7 + 70N
//   7 + 70N ≤ 4096 → N ≤ 58.4 → MaxKeysPerInternalNode = 58
//   Verify: 7 + 70*58 = 4067 ≤ 4096 ✓
const MaxKeysPerInternalNode = 58
