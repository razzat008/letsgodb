package btree

import (
	"github.com/razzat008/letsgodb/internal/storage"
)

type BTree struct {
	pager    *storage.Pager
	rootPage uint32
}

func NewBTree(pager *storage.Pager, rootPage uint32) *BTree {
	return &BTree{
		pager:    pager,
		rootPage: rootPage,
	}
}

func (t *BTree) RootPage() uint32 {
	return t.rootPage
}

func (t *BTree) Search(key string) (RowPointer, bool, error) {
	return t.search(key)
}

func (t *BTree) search(key string) (RowPointer, bool, error) {
	pageNum := t.rootPage
	for {
		pageData, err := t.pager.GetPage(pageNum)
		if err != nil {
			return RowPointer{}, false, err
		}

		node, err := DeserializeNode(pageData)
		if err != nil {
			return RowPointer{}, false, err
		}

		if node.IsLeaf {
			idx := findKeyIndex(node.Keys, key)
			if idx < len(node.Keys) && node.Keys[idx] == key {
				return node.Values[idx], true, nil
			}
			return RowPointer{}, false, nil
		}

		// Internal node: find child page to follow.
		// Separator key K routes keys < K to the left child and keys >= K to the right child.
		// Use upper-bound: find first key > searchKey; descend into child at that index.
		// If all keys <= searchKey, descend into the last child.
		childIdx := findChildIndex(node.Keys, key)
		pageNum = node.Children[childIdx]
	}
}

// findKeyIndex returns the first index where keys[idx] >= searchKey (lower bound).
// Used for leaf node exact-match and insertion-point searches.
// If all keys are < searchKey, returns len(keys).
func findKeyIndex(keys []string, searchKey string) int {
	lo, hi := 0, len(keys)
	for lo < hi {
		mid := lo + (hi-lo)/2
		if keys[mid] < searchKey {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo
}

// findChildIndex returns the child index for an internal node search (upper bound).
// Returns first index where keys[idx] > searchKey; if all keys <= searchKey, returns len(keys).
// This routes: child[0] for keys < Keys[0], child[i] for Keys[i-1] <= key < Keys[i], child[N] for key >= Keys[N-1].
func findChildIndex(keys []string, searchKey string) int {
	lo, hi := 0, len(keys)
	for lo < hi {
		mid := lo + (hi-lo)/2
		if keys[mid] <= searchKey {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo
}
