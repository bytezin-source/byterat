package main

import "testing"

func TestRedactArgs(t *testing.T) {
	in := []string{"sh", "gradlew", "-PRELEASE_STORE_PASS=abc", "-PRELEASE_KEY_PASS", "def", "--key-pass=ghi", "--ks-pass", "jkl", "--other", "keep"}
	got := redactArgs(in)

	want := []string{"sh", "gradlew", "-PRELEASE_STORE_PASS=***", "-PRELEASE_KEY_PASS", "***", "--key-pass=***", "--ks-pass", "***", "--other", "keep"}
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("arg %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestRedactArgsLeavesCleanArgs(t *testing.T) {
	in := []string{"-PPERM_ACCESS=1", "--max-random-weight", "1048576"}
	got := redactArgs(in)
	for i := range in {
		if got[i] != in[i] {
			t.Fatalf("arg %d changed: %q", i, got[i])
		}
	}
}
