package main

import (
	"encoding/csv"
	"fmt"
	"math/rand"
	"os"
	"time"

	"github.com/razzat008/letsgodb/internal/db"
	"github.com/razzat008/letsgodb/internal/storage"
	"github.com/razzat008/letsgodb/internal/storage/btree"
)

const (
	pointLookups = 100
	rangeQueries = 20
	lookupRuns   = 2
)

func main() {
	rowCounts := []int{1000, 5000}
	orders := []string{"sequential", "random"}
	modes := []bool{false, true} // index off, index on

	outFile, err := os.Create("benchmark_results.csv")
	if err != nil {
		panic(err)
	}
	defer outFile.Close()

	w := csv.NewWriter(outFile)
	w.Write([]string{"rows", "order", "mode", "operation", "avg_time_ns", "avg_page_reads"})
	w.Flush()

	for _, n := range rowCounts {
		for _, order := range orders {
			for _, mode := range modes {
				result := runBenchmark(n, order, mode)
				for _, r := range result {
					w.Write([]string{
						fmt.Sprint(n),
						order,
						map[bool]string{true: "on", false: "off"}[mode],
						r.operation,
						fmt.Sprint(r.avgTimeNs),
						fmt.Sprint(r.avgPageReads),
					})
				}
				w.Flush()
			}
		}
	}
}

type benchResult struct {
	operation     string
	avgTimeNs     int64
	avgPageReads  uint64
}

func runBenchmark(rowCount int, order string, indexOn bool) []benchResult {
	dbDir := fmt.Sprintf("data_bench")
	os.RemoveAll(dbDir)
	os.MkdirAll(dbDir, 0755)

	catalogFile := dbDir + "/catalog.db"
	os.WriteFile(catalogFile, nil, 0644)

	tablePath := dbDir + "/test.db"
	pager, err := storage.NewPager(tablePath)
	if err != nil {
		panic(err)
	}

	keys := make([]string, rowCount)
	for i := range keys {
		keys[i] = fmt.Sprintf("key%08d", i)
	}
	insertOrder := make([]int, rowCount)
	for i := range insertOrder {
		insertOrder[i] = i
	}
	if order == "random" {
		rng := rand.New(rand.NewSource(42))
		rng.Shuffle(rowCount, func(i, j int) { insertOrder[i], insertOrder[j] = insertOrder[j], insertOrder[i] })
	}

	var tree *btree.BTree
	if indexOn {
		rootPage := pager.AllocatePage()
		emptyLeaf, _ := btree.SerializeNode(&btree.Node{IsLeaf: true})
		pager.FlushPage(rootPage, emptyLeaf)
		tree = btree.NewBTree(pager, rootPage)
	}

	insertStart := time.Now()
	pager.ResetPageReadCount()
	for _, idx := range insertOrder {
		vals := []string{keys[idx], fmt.Sprint(idx)}
		pageNum, offset, err := db.InsertRow(pager, vals)
		if err != nil {
			panic(err)
		}
		if indexOn {
			if err := tree.Insert(keys[idx], btree.RowPointer{PageNum: pageNum, Offset: offset}); err != nil {
				panic(err)
			}
		}
	}
	insertTime := time.Since(insertStart).Nanoseconds()
	insertReads := pager.PageReadCount()

	correctnessCheck(pager, tree, rowCount)

	results := []benchResult{
		{"insert", insertTime, insertReads},
	}

	rng := rand.New(rand.NewSource(123))
	lookupKeys := make([]string, pointLookups)
	for i := range lookupKeys {
		lookupKeys[i] = keys[rng.Intn(rowCount)]
	}

	pointTotalTime := int64(0)
	pointTotalReads := uint64(0)
	for run := 0; run < lookupRuns; run++ {
		start := time.Now()
		pager.ResetPageReadCount()
		if indexOn {
			for _, k := range lookupKeys {
				tree.Search(k)
			}
		} else {
			for _, k := range lookupKeys {
				rows := db.ReadAllRows(pager)
				for _, r := range rows {
					if r[0] == k {
						break
					}
				}
				_ = rows
			}
		}
		pointTotalTime += time.Since(start).Nanoseconds()
		pointTotalReads += pager.PageReadCount()
	}
	results = append(results, benchResult{"point_lookup", pointTotalTime / int64(lookupRuns), pointTotalReads / uint64(lookupRuns)})

	rangeTotalTime := int64(0)
	rangeTotalReads := uint64(0)
	for run := 0; run < lookupRuns; run++ {
		start := time.Now()
		pager.ResetPageReadCount()
		for q := 0; q < rangeQueries; q++ {
			startIdx := rng.Intn(rowCount - 100)
			startKey := keys[startIdx]
			endKey := keys[startIdx+100]
			if indexOn {
				tree.RangeScan(startKey, endKey)
			} else {
				rows := db.ReadAllRows(pager)
				for _, r := range rows {
					if r[0] >= startKey && r[0] <= endKey {
					}
				}
				_ = rows
			}
		}
		rangeTotalTime += time.Since(start).Nanoseconds()
		rangeTotalReads += pager.PageReadCount()
	}
	results = append(results, benchResult{"range_lookup", rangeTotalTime / int64(lookupRuns), rangeTotalReads / uint64(lookupRuns)})

	os.RemoveAll(dbDir)
	return results
}

func correctnessCheck(pager *storage.Pager, tree *btree.BTree, expected int) {
	if tree != nil {
		ptrs, err := tree.RangeScan("", "\xff")
		if err != nil || len(ptrs) != expected {
			panic(fmt.Sprintf("correctness fail: index range scan got %d, want %d", len(ptrs), expected))
		}
	} else {
		rows := db.ReadAllRows(pager)
		if len(rows) != expected {
			panic(fmt.Sprintf("correctness fail: ReadAllRows got %d, want %d", len(rows), expected))
		}
	}
}
