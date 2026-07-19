package main

import "testing"

func TestParseRowCountsDefaults(t *testing.T) {
	got := parseRowCounts("")
	if len(got) != 3 || got[0] != 1000 || got[1] != 5000 || got[2] != 10000 {
		t.Fatalf("unexpected defaults: %v", got)
	}
}

func TestParseRowCountsCustom(t *testing.T) {
	got := parseRowCounts("10000, 50000,100000")
	if len(got) != 3 || got[0] != 10000 || got[1] != 50000 || got[2] != 100000 {
		t.Fatalf("unexpected parse output: %v", got)
	}
}

func TestParseRowCountsRejectsInvalid(t *testing.T) {
	assertPanics(t, func() { parseRowCounts("1000,not-a-number") })
	assertPanics(t, func() { parseRowCounts("0") })
	assertPanics(t, func() { parseRowCounts("  ,  ") })
}

func TestBuildBenchmarkKeysLexicalOrder(t *testing.T) {
	keys := buildBenchmarkKeys(120)
	if keys[0] != "000" || keys[9] != "009" || keys[10] != "010" || keys[119] != "119" {
		t.Fatalf("unexpected key formatting: first=%q tenth=%q eleventh=%q last=%q", keys[0], keys[9], keys[10], keys[119])
	}

	for i := 1; i < len(keys); i++ {
		if keys[i-1] > keys[i] {
			t.Fatalf("keys are not lexicographically sorted at %d: %q > %q", i, keys[i-1], keys[i])
		}
	}
}

func assertPanics(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatalf("expected panic")
		}
	}()
	fn()
}
