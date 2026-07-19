package main

import (
	"encoding/csv"
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"strings"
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
	rowCounts := parseRowCounts(os.Getenv("LETSGODB_BENCH_ROWS"))
	orders := []string{"sequential", "random"}
	modes := []bool{false, true} // index off, index on

	outFile, err := os.OpenFile("benchmark_results.csv", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		panic(err)
	}
	defer outFile.Close()

	fileInfo, err := outFile.Stat()
	if err != nil {
		panic(err)
	}
	needsHeader := fileInfo.Size() == 0

	w := csv.NewWriter(outFile)
	if needsHeader {
		w.Write([]string{"rows", "order", "mode", "operation", "avg_time_ns", "avg_disk_page_reads", "avg_logical_page_accesses"})
		w.Flush()
	}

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
						fmt.Sprint(r.avgDiskPageReads),
						fmt.Sprint(r.avgLogicalPageAccesses),
					})
				}
				w.Flush()
			}
		}
	}
}

type benchResult struct {
	operation              string
	avgTimeNs              int64
	avgDiskPageReads       uint64
	avgLogicalPageAccesses uint64
}

func parseRowCounts(raw string) []int {
	if strings.TrimSpace(raw) == "" {
		return []int{1000, 5000, 10000}
	}

	parts := strings.Split(raw, ",")
	out := make([]int, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		n, err := strconv.Atoi(trimmed)
		if err != nil || n <= 0 {
			panic(fmt.Sprintf("invalid row count %q in LETSGODB_BENCH_ROWS", trimmed))
		}
		out = append(out, n)
	}

	if len(out) == 0 {
		panic("LETSGODB_BENCH_ROWS must include at least one positive integer")
	}

	return out
}

func buildBenchmarkKeys(rowCount int) []string {
	keys := make([]string, rowCount)
	width := len(fmt.Sprint(rowCount - 1))
	for i := range keys {
		keys[i] = fmt.Sprintf("%0*d", width, i)
	}
	return keys
}

func runBenchmark(rowCount int, order string, indexOn bool) []benchResult {
	if rowCount <= 100 {
		panic("rowCount must be > 100 to run range benchmarks")
	}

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

	keys := buildBenchmarkKeys(rowCount)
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
	pager.ResetPageCounters()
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
	insertDiskReads := pager.PageReadCount()
	insertAccesses := pager.PageAccessCount()

	correctnessCheck(pager, tree, rowCount)

	results := []benchResult{
		{"insert", insertTime, insertDiskReads, insertAccesses},
	}

	rng := rand.New(rand.NewSource(123))
	lookupKeys := make([]string, pointLookups)
	for i := range lookupKeys {
		lookupKeys[i] = keys[rng.Intn(rowCount)]
	}

	pointTotalTime := int64(0)
	pointTotalDiskReads := uint64(0)
	pointTotalAccesses := uint64(0)
	for run := 0; run < lookupRuns; run++ {
		start := time.Now()
		pager.ResetPageCounters()
		if indexOn {
			for _, k := range lookupKeys {
				tree.Search(k)
			}
		} else {
			rows := db.ReadAllRows(pager)
			for _, k := range lookupKeys {
				for _, r := range rows {
					if r[0] == k {
						break
					}
				}
			}
			_ = rows
		}
		pointTotalTime += time.Since(start).Nanoseconds()
		pointTotalDiskReads += pager.PageReadCount()
		pointTotalAccesses += pager.PageAccessCount()
	}
	results = append(results, benchResult{"point_lookup", pointTotalTime / int64(lookupRuns), pointTotalDiskReads / uint64(lookupRuns), pointTotalAccesses / uint64(lookupRuns)})

	rangeTotalTime := int64(0)
	rangeTotalDiskReads := uint64(0)
	rangeTotalAccesses := uint64(0)
	for run := 0; run < lookupRuns; run++ {
		start := time.Now()
		pager.ResetPageCounters()
		var rows [][]string
		if !indexOn {
			rows = db.ReadAllRows(pager)
		}
		for q := 0; q < rangeQueries; q++ {
			startIdx := rng.Intn(rowCount - 100)
			startKey := keys[startIdx]
			endKey := keys[startIdx+100]
			if indexOn {
				tree.RangeScan(startKey, endKey)
			} else {
				for _, r := range rows {
					if r[0] >= startKey && r[0] <= endKey {
					}
				}
			}
		}
		rangeTotalTime += time.Since(start).Nanoseconds()
		rangeTotalDiskReads += pager.PageReadCount()
		rangeTotalAccesses += pager.PageAccessCount()
	}
	results = append(results, benchResult{"range_lookup", rangeTotalTime / int64(lookupRuns), rangeTotalDiskReads / uint64(lookupRuns), rangeTotalAccesses / uint64(lookupRuns)})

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
