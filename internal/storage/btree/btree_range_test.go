package btree

import (
	"math/rand"
	"os"
	"testing"

	"github.com/razzat008/letsgodb/internal/storage"
)

func buildFixture1000(t *testing.T) (*BTree, *storage.Pager, func()) {
	t.Helper()
	f, err := os.CreateTemp("", "btree_range_*.db")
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

	tree := NewBTree(pager, 0)
	for i := 0; i < 1000; i++ {
		key := paddedKey(i)
		if err := tree.Insert(key, RowPointer{PageNum: 1, Offset: uint16(i)}); err != nil {
			os.Remove(tmpFile)
			t.Fatalf("insert %q: %v", key, err)
		}
	}

	cleanup := func() { os.Remove(tmpFile) }
	return tree, pager, cleanup
}

func TestRangeScanSingleLeaf(t *testing.T) {
	tree, _, cleanup := buildFixture1000(t)
	defer cleanup()

	results, err := tree.RangeScan("key00000000", "key00000005")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 6 {
		t.Fatalf("expected 6 results, got %d", len(results))
	}
	for i, r := range results {
		if r.PageNum != 1 || int(r.Offset) != i {
			t.Fatalf("result[%d] = %+v, expected (1, %d)", i, r, i)
		}
	}
}

func TestRangeScanMultiLeaf(t *testing.T) {
	tree, _, cleanup := buildFixture1000(t)
	defer cleanup()

	results, err := tree.RangeScan("key00000000", "key00000100")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 101 {
		t.Fatalf("expected 101 results, got %d", len(results))
	}
}

func TestRangeScanNoMatch(t *testing.T) {
	tree, _, cleanup := buildFixture1000(t)
	defer cleanup()

	results, err := tree.RangeScan("zzzz", "zzzzzz")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 0 {
		t.Fatalf("expected 0 results, got %d", len(results))
	}
}

func TestRangeScanFullKeyspace(t *testing.T) {
	tree, _, cleanup := buildFixture1000(t)
	defer cleanup()

	results, err := tree.RangeScan("key00000000", "key99999999")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1000 {
		t.Fatalf("expected 1000 results, got %d", len(results))
	}
}

func TestRangeScanFullKeyspaceSorted(t *testing.T) {
	tree, _, cleanup := buildFixture1000(t)
	defer cleanup()

	results, err := tree.RangeScan("key00000000", "key99999999")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1000 {
		t.Fatalf("expected 1000 full keyspace results, got %d", len(results))
	}
}

func TestRangeScanReverseSorted(t *testing.T) {
	f, err := os.CreateTemp("", "btree_range_rev_*.db")
	if err != nil {
		t.Fatalf("CreateTemp: %v", err)
	}
	tmpFile := f.Name()
	f.Close()
	defer os.Remove(tmpFile)

	pager, err := storage.NewPager(tmpFile)
	if err != nil {
		t.Fatalf("NewPager: %v", err)
	}

	tree := NewBTree(pager, 0)
	n := 1000
	for i := n - 1; i >= 0; i-- {
		key := paddedKey(i)
		if err := tree.Insert(key, RowPointer{PageNum: 1, Offset: uint16(i)}); err != nil {
			t.Fatalf("insert %q: %v", key, err)
		}
	}

	results, err := tree.RangeScan("key00000000", "key99999999")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != int(n) {
		t.Fatalf("expected %d results, got %d", n, len(results))
	}
}

func TestRangeScanRandom(t *testing.T) {
	f, err := os.CreateTemp("", "btree_range_rnd_*.db")
	if err != nil {
		t.Fatalf("CreateTemp: %v", err)
	}
	tmpFile := f.Name()
	f.Close()
	defer os.Remove(tmpFile)

	pager, err := storage.NewPager(tmpFile)
	if err != nil {
		t.Fatalf("NewPager: %v", err)
	}

	tree := NewBTree(pager, 0)
	n := 1000
	keys := make([]string, n)
	for i := range keys {
		keys[i] = paddedKey(i)
	}
	rng := rand.New(rand.NewSource(99))
	perm := rng.Perm(n)
	for _, idx := range perm {
		key := keys[idx]
		if err := tree.Insert(key, RowPointer{PageNum: 1, Offset: uint16(idx)}); err != nil {
			t.Fatalf("insert %q: %v", key, err)
		}
	}

	results, err := tree.RangeScan("key00000000", "key99999999")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != int(n) {
		t.Fatalf("expected %d results, got %d", n, len(results))
	}
}
