package btree

import (
	"fmt"
	"math/rand"
	"os"
	"sort"
	"testing"

	"github.com/razzat008/letsgodb/internal/storage"
)

func paddedKey(i int) string {
	return fmt.Sprintf("key%08d", i)
}

func newTestBTree(t *testing.T) (*BTree, *storage.Pager, func()) {
	t.Helper()
	f, err := os.CreateTemp("", "btree_test_*.db")
	if err != nil {
		t.Fatalf("CreateTemp: %v", err)
	}
	tmpFile := f.Name()
	f.Close()
	pager, err := storage.NewPager(tmpFile)
	if err != nil {
		os.Remove(tmpFile)
		t.Fatalf("NewPager: %v", err)
	}
	cleanup := func() { os.Remove(tmpFile) }
	return NewBTree(pager, 0), pager, cleanup
}

func TestInsertOneKey(t *testing.T) {
	tree, _, cleanup := newTestBTree(t)
	defer cleanup()

	err := tree.Insert("alice", RowPointer{PageNum: 1, Offset: 10})
	if err != nil {
		t.Fatal(err)
	}

	ptr, found, err := tree.Search("alice")
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatal("expected to find 'alice'")
	}
	if ptr.PageNum != 1 || ptr.Offset != 10 {
		t.Fatalf("wrong pointer: %+v", ptr)
	}
}

func TestInsertMaxKeysNoSplit(t *testing.T) {
	tree, _, cleanup := newTestBTree(t)
	defer cleanup()

	for i := 0; i < MaxKeysPerLeafNode; i++ {
		key := string(rune('A' + i))
		err := tree.Insert(key, RowPointer{PageNum: 1, Offset: uint16(i)})
		if err != nil {
			t.Fatalf("insert %q: %v", key, err)
		}
	}

	for i := 0; i < MaxKeysPerLeafNode; i++ {
		key := string(rune('A' + i))
		_, found, err := tree.Search(key)
		if err != nil {
			t.Fatal(err)
		}
		if !found {
			t.Fatalf("expected to find %q", key)
		}
	}
}

func TestInsertOneSplit(t *testing.T) {
	tree, _, cleanup := newTestBTree(t)
	defer cleanup()

	n := MaxKeysPerLeafNode + 1
	for i := 0; i < n; i++ {
		key := paddedKey(i)
		err := tree.Insert(key, RowPointer{PageNum: 1, Offset: uint16(i)})
		if err != nil {
			t.Fatalf("insert %q: %v", key, err)
		}
	}

	if tree.RootPage() == 0 {
		t.Fatal("root page is 0 after insert")
	}

	rootData, err := tree.pager.GetPage(tree.RootPage())
	if err != nil {
		t.Fatal(err)
	}
	rootNode, err := DeserializeNode(rootData)
	if err != nil {
		t.Fatal(err)
	}
	if rootNode.IsLeaf {
		t.Fatal("expected internal root after split")
	}
	if len(rootNode.Children) != 2 {
		t.Fatalf("expected 2 children, got %d", len(rootNode.Children))
	}

	for i := 0; i < n; i++ {
		key := paddedKey(i)
		_, found, err := tree.Search(key)
		if err != nil {
			t.Fatal(err)
		}
		if !found {
			t.Fatalf("expected to find %q", key)
		}
	}
}

func TestInsertMultiLevelSplit(t *testing.T) {
	tree, pager, cleanup := newTestBTree(t)
	defer cleanup()

	n := MaxKeysPerLeafNode * 3
	for i := 0; i < n; i++ {
		key := paddedKey(i)
		err := tree.Insert(key, RowPointer{PageNum: 1, Offset: uint16(i)})
		if err != nil {
			t.Fatalf("insert %q: %v", key, err)
		}
	}

	rootData, err := pager.GetPage(tree.RootPage())
	if err != nil {
		t.Fatal(err)
	}
	rootNode, err := DeserializeNode(rootData)
	if err != nil {
		t.Fatal(err)
	}
	if rootNode.IsLeaf {
		t.Fatal("expected internal root")
	}
	if len(rootNode.Children) < 2 {
		t.Fatalf("expected at least 2 children under root")
	}

	for i := 0; i < n; i++ {
		key := paddedKey(i)
		_, found, err := tree.Search(key)
		if err != nil {
			t.Fatal(err)
		}
		if !found {
			t.Fatalf("expected to find %q", key)
		}
	}
}

func TestInsertSorted1000(t *testing.T) {
	tree, _, cleanup := newTestBTree(t)
	defer cleanup()

	n := 1000
	for i := 0; i < n; i++ {
		key := paddedKey(i)
		err := tree.Insert(key, RowPointer{PageNum: 1, Offset: uint16(i)})
		if err != nil {
			t.Fatalf("insert %q: %v", key, err)
		}
	}
	for i := 0; i < n; i++ {
		key := paddedKey(i)
		_, found, err := tree.Search(key)
		if err != nil {
			t.Fatal(err)
		}
		if !found {
			t.Fatalf("expected to find %q at %d", key, i)
		}
	}
}

func TestInsertReverseSorted1000(t *testing.T) {
	tree, _, cleanup := newTestBTree(t)
	defer cleanup()

	n := 1000
	for i := n - 1; i >= 0; i-- {
		key := paddedKey(i)
		err := tree.Insert(key, RowPointer{PageNum: 1, Offset: uint16(i)})
		if err != nil {
			t.Fatalf("insert %q: %v", key, err)
		}
	}
	for i := 0; i < n; i++ {
		key := paddedKey(i)
		_, found, err := tree.Search(key)
		if err != nil {
			t.Fatal(err)
		}
		if !found {
			t.Fatalf("expected to find %q", key)
		}
	}
}

func TestInsertRandom1000(t *testing.T) {
	tree, _, cleanup := newTestBTree(t)
	defer cleanup()

	n := 1000
	keys := make([]string, n)
	for i := range keys {
		keys[i] = paddedKey(i)
	}

	rng := rand.New(rand.NewSource(42))
	perm := rng.Perm(n)

	for _, idx := range perm {
		key := keys[idx]
		err := tree.Insert(key, RowPointer{PageNum: 1, Offset: uint16(idx)})
		if err != nil {
			t.Fatalf("insert %q: %v", key, err)
		}
	}

	sort.Strings(keys)
	for _, key := range keys {
		_, found, err := tree.Search(key)
		if err != nil {
			t.Fatal(err)
		}
		if !found {
			t.Fatalf("expected to find %q", key)
		}
	}
}

func TestInsertDuplicate(t *testing.T) {
	tree, _, cleanup := newTestBTree(t)
	defer cleanup()

	err := tree.Insert("alice", RowPointer{PageNum: 1, Offset: 10})
	if err != nil {
		t.Fatal(err)
	}

	err = tree.Insert("alice", RowPointer{PageNum: 1, Offset: 20})
	if err != ErrDuplicateKey {
		t.Fatalf("expected ErrDuplicateKey, got %v", err)
	}

	ptr, found, err := tree.Search("alice")
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatal("expected to still find 'alice'")
	}
	if ptr.PageNum != 1 || ptr.Offset != 10 {
		t.Fatalf("expected original pointer (1,10), got %+v", ptr)
	}
}

func TestRootIsLeafAfterInsert(t *testing.T) {
	tree, _, cleanup := newTestBTree(t)
	defer cleanup()

	err := tree.Insert("a", RowPointer{PageNum: 1, Offset: 0})
	if err != nil {
		t.Fatal(err)
	}

	rootData, err := tree.pager.GetPage(tree.RootPage())
	if err != nil {
		t.Fatal(err)
	}
	rootNode, err := DeserializeNode(rootData)
	if err != nil {
		t.Fatal(err)
	}
	if !rootNode.IsLeaf {
		t.Fatal("root should be a leaf for a single key")
	}
}

func TestTreeHeightLogarithmic(t *testing.T) {
	tree, pager, cleanup := newTestBTree(t)
	defer cleanup()

	n := 1000
	for i := 0; i < n; i++ {
		key := paddedKey(i)
		if err := tree.Insert(key, RowPointer{PageNum: 1, Offset: uint16(i)}); err != nil {
			t.Fatalf("insert %q: %v", key, err)
		}
	}

	height := computeHeight(pager, tree.RootPage())
	t.Logf("tree height for %d keys: %d", n, height)

	maxHeight := 5
	if height > maxHeight {
		t.Fatalf("tree height %d exceeds expected max %d (log_F(N) with fanout ~%d)", height, maxHeight, MaxKeysPerInternalNode)
	}
}

func TestSearchPageAccessMatchesTreeHeight(t *testing.T) {
	tree, pager, cleanup := newTestBTree(t)
	defer cleanup()

	n := 1000
	for i := 0; i < n; i++ {
		key := paddedKey(i)
		if err := tree.Insert(key, RowPointer{PageNum: 1, Offset: uint16(i)}); err != nil {
			t.Fatalf("insert %q: %v", key, err)
		}
	}

	height := computeHeight(pager, tree.RootPage())
	if height == 0 {
		t.Fatalf("computed height is 0")
	}

	samples := []string{paddedKey(0), paddedKey(n / 2), paddedKey(n - 1)}
	for _, key := range samples {
		pager.ResetPageCounters()
		_, found, err := tree.Search(key)
		if err != nil {
			t.Fatalf("search %q: %v", key, err)
		}
		if !found {
			t.Fatalf("expected to find %q", key)
		}
		accesses := pager.PageAccessCount()
		if accesses == 0 {
			t.Fatalf("expected non-zero page accesses for %q", key)
		}
		if accesses > uint64(height+1) {
			t.Fatalf("search %q used %d page accesses, expected <= %d (height=%d)", key, accesses, height+1, height)
		}
	}
}

func computeHeight(pager *storage.Pager, pageNum uint32) int {
	data, err := pager.GetPage(pageNum)
	if err != nil {
		return 0
	}
	node, err := DeserializeNode(data)
	if err != nil {
		return 0
	}
	if node.IsLeaf {
		return 1
	}
	if len(node.Children) == 0 {
		return 1
	}
	return 1 + computeHeight(pager, node.Children[0])
}
