package main

import (
	"sync"
	"testing"
)

// Find copies mapping fields before releasing the store mutex; an upsert may
// rewrite them concurrently. Run with -race.
func TestOverlayFindConcurrentUpsert(t *testing.T) {
	store := NewOverlayStore(t.TempDir())
	tpl1, err := store.SaveTemplate("one", "", "", "pkg", "<html>one</html>")
	if err != nil {
		t.Fatal(err)
	}
	tpl2, err := store.SaveTemplate("two", "", "", "pkg", "<html>two</html>")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertMappings("uid", []string{"pkg"}, tpl1.ID, overlayModeAlways); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				store.Find("uid", "pkg")
				store.EnabledFor("uid", "pkg")
				store.ListMappings("uid")
			}
		}()
	}
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				id := tpl1.ID
				if j%2 == 0 {
					id = tpl2.ID
				}
				store.UpsertMappings("uid", []string{"pkg"}, id, overlayModeAlways)
				store.MarkShown("uid", "pkg")
				store.MarkSubmitted("uid", "pkg")
			}
		}()
	}
	wg.Wait()

	if !store.EnabledFor("uid", "pkg") {
		t.Fatal("mapping lost during concurrent upserts")
	}
}
