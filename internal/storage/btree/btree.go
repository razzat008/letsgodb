package btree

import (
	"errors"
	"fmt"

	"github.com/razzat008/letsgodb/internal/storage"
)

var ErrDuplicateKey = errors.New("duplicate key")

type BTree struct {
	pager    *storage.Pager
	rootPage uint32
	hasRoot  bool
}

func NewBTree(pager *storage.Pager, rootPage uint32) *BTree {
	return &BTree{
		pager:    pager,
		rootPage: rootPage,
		hasRoot:  rootPage != 0,
	}
}

func (t *BTree) RootPage() uint32 {
	return t.rootPage
}

func (t *BTree) Search(key string) (RowPointer, bool, error) {
	if !t.hasRoot {
		return RowPointer{}, false, nil
	}
	pageData, _, err := t.findLeaf(key)
	if err != nil {
		return RowPointer{}, false, err
	}
	node, err := DeserializeNode(pageData)
	if err != nil {
		return RowPointer{}, false, err
	}
	idx := findKeyIndex(node.Keys, key)
	if idx < len(node.Keys) && node.Keys[idx] == key {
		return node.Values[idx], true, nil
	}
	return RowPointer{}, false, nil
}

// findLeaf descends from root to the leaf page that would contain key.
// Returns the leaf page data and the leaf page number.
func (t *BTree) findLeaf(key string) ([]byte, uint32, error) {
	pageNum := t.rootPage
	for {
		pageData, err := t.pager.GetPage(pageNum)
		if err != nil {
			return nil, 0, err
		}
		node, err := DeserializeNode(pageData)
		if err != nil {
			return nil, 0, err
		}
		if node.IsLeaf {
			return pageData, pageNum, nil
		}
		childIdx := findChildIndex(node.Keys, key)
		pageNum = node.Children[childIdx]
	}
}

func (t *BTree) RangeScan(startKey, endKey string) ([]RowPointer, error) {
	if !t.hasRoot {
		return nil, nil
	}

	pageData, pageNum, err := t.findLeaf(startKey)
	if err != nil {
		return nil, err
	}

	var results []RowPointer
	for {
		node, err := DeserializeNode(pageData)
		if err != nil {
			return nil, err
		}

		startIdx := findKeyIndex(node.Keys, startKey)
		for i := startIdx; i < len(node.Keys); i++ {
			if node.Keys[i] > endKey {
				return results, nil
			}
			results = append(results, node.Values[i])
		}

		if node.NextLeaf == 0 {
			break
		}
		pageNum = node.NextLeaf
		pageData, err = t.pager.GetPage(pageNum)
		if err != nil {
			return nil, err
		}
		startKey = ""
	}
	return results, nil
}

type pathEntry struct {
	pageNum  uint32
	node     *Node
	childIdx int
}

func (t *BTree) writeNode(pageNum uint32, n *Node) error {
	data, err := SerializeNode(n)
	if err != nil {
		return fmt.Errorf("serialize node for page %d: %w", pageNum, err)
	}
	return t.pager.FlushPage(pageNum, data)
}

func (t *BTree) Insert(key string, ptr RowPointer) error {
	if !t.hasRoot {
		pageNum := t.pager.AllocatePage()
		leaf := &Node{
			IsLeaf: true,
			Keys:   []string{key},
			Values: []RowPointer{ptr},
		}
		if err := t.writeNode(pageNum, leaf); err != nil {
			return err
		}
		t.rootPage = pageNum
		t.hasRoot = true
		return nil
	}

	path := []pathEntry{}
	pageNum := t.rootPage

	for {
		pageData, err := t.pager.GetPage(pageNum)
		if err != nil {
			return err
		}
		node, err := DeserializeNode(pageData)
		if err != nil {
			return err
		}

		if node.IsLeaf {
			idx := findKeyIndex(node.Keys, key)
			if idx < len(node.Keys) && node.Keys[idx] == key {
				return ErrDuplicateKey
			}
			node.Keys = insertAt(node.Keys, idx, key)
			node.Values = insertAtVal(node.Values, idx, ptr)

			return t.propagateSplit(path, node, pageNum)
		}

		childIdx := findChildIndex(node.Keys, key)
		path = append(path, pathEntry{pageNum: pageNum, node: node, childIdx: childIdx})
		pageNum = node.Children[childIdx]
	}
}

func (t *BTree) propagateSplit(path []pathEntry, leaf *Node, leafPage uint32) error {
	if len(leaf.Keys) > MaxKeysPerLeafNode {
		rightKeys, rightVals, separator := splitLeaf(leaf)
		rightPage := t.pager.AllocatePage()
		rightLeaf := &Node{
			IsLeaf:   true,
			Keys:     rightKeys,
			Values:   rightVals,
			NextLeaf: leaf.NextLeaf,
		}
		leaf.NextLeaf = rightPage

		if err := t.writeNode(leafPage, leaf); err != nil {
			return err
		}
		if err := t.writeNode(rightPage, rightLeaf); err != nil {
			return err
		}

		return t.insertIntoParent(path, separator, rightPage)
	}

	return t.writeNode(leafPage, leaf)
}

func splitLeaf(n *Node) ([]string, []RowPointer, string) {
	mid := len(n.Keys) / 2
	rightKeys := make([]string, len(n.Keys[mid:]))
	copy(rightKeys, n.Keys[mid:])
	rightVals := make([]RowPointer, len(n.Values[mid:]))
	copy(rightVals, n.Values[mid:])

	n.Keys = n.Keys[:mid]
	n.Values = n.Values[:mid]

	return rightKeys, rightVals, rightKeys[0]
}

func (t *BTree) insertIntoParent(path []pathEntry, key string, rightChild uint32) error {
	if len(path) == 0 {
		newRoot := t.pager.AllocatePage()
		root := &Node{
			IsLeaf:   false,
			Keys:     []string{key},
			Children: []uint32{t.rootPage, rightChild},
		}
		if err := t.writeNode(newRoot, root); err != nil {
			return err
		}
		t.rootPage = newRoot
		return nil
	}

	parent := path[len(path)-1]
	parent.node.Keys = insertAt(parent.node.Keys, parent.childIdx, key)
	parent.node.Children = insertAtU32(parent.node.Children, parent.childIdx+1, rightChild)

	if len(parent.node.Keys) > MaxKeysPerInternalNode {
		rightKeys, rightChildren, medKey := splitInternal(parent.node)
		rightPage := t.pager.AllocatePage()
		rightNode := &Node{
			IsLeaf:   false,
			Keys:     rightKeys,
			Children: rightChildren,
		}

		if err := t.writeNode(parent.pageNum, parent.node); err != nil {
			return err
		}
		if err := t.writeNode(rightPage, rightNode); err != nil {
			return err
		}

		return t.insertIntoParent(path[:len(path)-1], medKey, rightPage)
	}

	return t.writeNode(parent.pageNum, parent.node)
}

func splitInternal(n *Node) ([]string, []uint32, string) {
	mid := len(n.Keys) / 2
	medKey := n.Keys[mid]

	rightKeys := make([]string, len(n.Keys[mid+1:]))
	copy(rightKeys, n.Keys[mid+1:])
	rightChildren := make([]uint32, len(n.Children[mid+1:]))
	copy(rightChildren, n.Children[mid+1:])

	n.Keys = n.Keys[:mid]
	n.Children = n.Children[:mid+1]

	return rightKeys, rightChildren, medKey
}

func insertAt(s []string, idx int, val string) []string {
	s = append(s, "")
	copy(s[idx+1:], s[idx:])
	s[idx] = val
	return s
}

func insertAtVal(s []RowPointer, idx int, val RowPointer) []RowPointer {
	s = append(s, RowPointer{})
	copy(s[idx+1:], s[idx:])
	s[idx] = val
	return s
}

func insertAtU32(s []uint32, idx int, val uint32) []uint32 {
	s = append(s, 0)
	copy(s[idx+1:], s[idx:])
	s[idx] = val
	return s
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
