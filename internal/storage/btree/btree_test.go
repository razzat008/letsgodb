package btree

import (
	"os"
	"testing"

	"github.com/razzat008/letsgodb/internal/storage"
)

func build3LevelTree(t *testing.T, pager *storage.Pager) uint32 {
	t.Helper()

	leaf4 := &Node{
		IsLeaf:   true,
		Keys:     []string{"a", "b", "c"},
		Values:   []RowPointer{{10, 0}, {10, 10}, {10, 20}},
		NextLeaf: 5,
	}
	leaf5 := &Node{
		IsLeaf:   true,
		Keys:     []string{"d", "e", "f"},
		Values:   []RowPointer{{10, 30}, {10, 40}, {10, 50}},
		NextLeaf: 6,
	}
	leaf6 := &Node{
		IsLeaf:   true,
		Keys:     []string{"g", "h", "i"},
		Values:   []RowPointer{{10, 60}, {10, 70}, {10, 80}},
		NextLeaf: 7,
	}
	leaf7 := &Node{
		IsLeaf:   true,
		Keys:     []string{"j", "k", "l"},
		Values:   []RowPointer{{10, 90}, {10, 100}, {10, 110}},
		NextLeaf: 0,
	}

	leaves := []*Node{leaf4, leaf5, leaf6, leaf7}
	leafPages := []uint32{4, 5, 6, 7}
	for i, leaf := range leaves {
		data, err := SerializeNode(leaf)
		if err != nil {
			t.Fatalf("serialize leaf %d: %v", i, err)
		}
		if err := pager.WritePage(int(leafPages[i]), data); err != nil {
			t.Fatalf("write leaf page %d: %v", leafPages[i], err)
		}
	}

	internal2 := &Node{
		IsLeaf:   false,
		Keys:     []string{"d"},
		Children: []uint32{4, 5},
	}
	internal3 := &Node{
		IsLeaf:   false,
		Keys:     []string{"j"},
		Children: []uint32{6, 7},
	}

	for i, inter := range []*Node{internal2, internal3} {
		data, err := SerializeNode(inter)
		if err != nil {
			t.Fatalf("serialize internal %d: %v", i, err)
		}
		if err := pager.WritePage(int([]uint32{2, 3}[i]), data); err != nil {
			t.Fatalf("write internal page %d: %v", i, []uint32{2, 3}[i])
		}
	}

	root := &Node{
		IsLeaf:   false,
		Keys:     []string{"g"},
		Children: []uint32{2, 3},
	}
	data, err := SerializeNode(root)
	if err != nil {
		t.Fatalf("serialize root: %v", err)
	}
	if err := pager.WritePage(1, data); err != nil {
		t.Fatalf("write root page: %v", err)
	}

	return 1
}

func TestSearch(t *testing.T) {
	f, err := os.CreateTemp("", "btree_search_*.db")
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
	rootPage := build3LevelTree(t, pager)

	tree := NewBTree(pager, rootPage)

	// Key in first leaf
	ptr, found, err := tree.Search("a")
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatal("expected to find 'a'")
	}
	if ptr.PageNum != 10 || ptr.Offset != 0 {
		t.Fatalf("wrong pointer: %+v", ptr)
	}

	// Key in last leaf
	ptr, found, err = tree.Search("l")
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatal("expected to find 'l'")
	}
	if ptr.PageNum != 10 || ptr.Offset != 110 {
		t.Fatalf("wrong pointer for 'l': %+v", ptr)
	}

	// Boundary key: separator "d" appears in leaf 5
	// Root: g→child[0]=page2, Internal2: d→child[1]=page5
	ptr, found, err = tree.Search("d")
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatal("expected to find boundary key 'd'")
	}
	if ptr.PageNum != 10 || ptr.Offset != 30 {
		t.Fatalf("wrong pointer for 'd': %+v", ptr)
	}

	// Key that doesn't exist
	_, found, err = tree.Search("x")
	if err != nil {
		t.Fatal(err)
	}
	if found {
		t.Fatal("expected 'x' to not be found")
	}

	// Key between leaves: "cd" doesn't exist
	_, found, err = tree.Search("cd")
	if err != nil {
		t.Fatal(err)
	}
	if found {
		t.Fatal("expected 'cd' to not be found")
	}
}
