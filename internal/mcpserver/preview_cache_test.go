package mcpserver

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bYiyLi/kg-os/internal/kernel"
)

func TestViewDocKeepsUserDataAndResolvesOnlyNavigation(t *testing.T) {
	doc := newViewDoc()
	anchor := doc.reserve()
	doc.lines = append(doc.lines, "# Header", "")
	doc.addIndexLine(func() string { return "| Details | " + doc.offset(anchor) + " | " + doc.length(anchor) + " |" })
	doc.lines = append(doc.lines, "")
	if err := doc.begin(anchor); err != nil {
		t.Fatal(err)
	}
	raw := "A user-defined body with ~A1O~ and ~A1L~ as literal text"
	doc.lines = append(doc.lines, raw)
	if err := doc.end(anchor); err != nil {
		t.Fatal(err)
	}
	result, err := doc.finish()
	if err != nil {
		t.Fatal(err)
	}
	if len(result) != 5 || result[2] != "| Details | 4 | 1 |" || result[4] != raw {
		t.Fatalf("navigation/body mismatch: %#v", result)
	}
}

func TestViewDocKeepsUserMarkerInIndexedTitle(t *testing.T) {
	doc := newViewDoc()
	id := doc.reserve()
	title := "A title with ~A1O~ and ~A1L~ user text"
	doc.addIndexLine(func() string { return "| " + title + " | " + doc.offset(id) + " | " + doc.length(id) + " |" })
	if err := doc.begin(id); err != nil {
		t.Fatal(err)
	}
	doc.lines = append(doc.lines, "# detail")
	if err := doc.end(id); err != nil {
		t.Fatal(err)
	}
	lines, err := doc.finish()
	if err != nil || len(lines) != 2 || lines[0] != "| "+title+" | 1 | 1 |" {
		t.Fatalf("user-controlled index marker changed: %v %v", lines, err)
	}
}

func TestPreviewCacheExpiresPrunesAndSeparatesPrincipals(t *testing.T) {
	now := time.Now()
	server := &Server{}
	server.previewCache.entries = map[string]previewCacheEntry{
		"expired": {lines: []string{"old"}, expires: now.Add(-time.Second), principal: "admin", fingerprint: "old-fingerprint"},
		"live":    {lines: []string{"current"}, expires: now.Add(time.Minute), principal: "admin", fingerprint: "live-fingerprint"},
	}
	server.previewCache.order = []string{"expired", "live"}
	server.previewCache.byFingerprint = map[previewCacheKey]string{
		{principal: "admin", fingerprint: "old-fingerprint"}:  "expired",
		{principal: "admin", fingerprint: "live-fingerprint"}: "live",
	}
	server.previewCache.prune(now)
	if len(server.previewCache.order) != 1 || server.previewCache.order[0] != "live" || len(server.previewCache.entries) != 1 || server.previewCache.byFingerprint[previewCacheKey{principal: "admin", fingerprint: "old-fingerprint"}] != "" {
		t.Fatalf("cache not pruned: entries=%d order=%v", len(server.previewCache.entries), server.previewCache.order)
	}
	for i := 0; i < 200; i++ {
		id := strconv.Itoa(i)
		server.previewCache.entries[id] = previewCacheEntry{expires: now.Add(-time.Second), principal: "admin"}
		server.previewCache.order = append(server.previewCache.order, id)
		server.previewCache.prune(now)
		if len(server.previewCache.order) != 1 {
			t.Fatal("expired order accumulated")
		}
	}
	for _, test := range []struct {
		principal, revision string
		expired             bool
	}{
		{"admin", "live", false}, {"attacker", "live", true}, {"admin", "expired", true},
	} {
		limit := 100
		result, err := server.preview(context.Background(), test.principal, PreviewInput{ViewRevision: test.revision, Limit: &limit})
		if test.expired {
			if err == nil || !strings.Contains(err.Error(), "VIEW_EXPIRED") {
				t.Fatalf("revision isolation failure: %#v %v", result, err)
			}
		} else if err != nil || result.Preview != "current\n" {
			t.Fatalf("valid revision failed: %#v %v", result, err)
		}
	}
}
func TestPreviewCacheFingerprintHitAndPrincipalIsolation(t *testing.T) {
	cache := &previewCache{}
	key := previewCacheKey{principal: "admin", fingerprint: "same-head-set"}
	builds := 0
	build := func() ([]string, error) { builds++; return []string{"complete", "view"}, nil }
	firstRevision, first, err := cache.getOrBuild(context.Background(), key, 4, time.Minute, build)
	if err != nil || firstRevision == "" || len(first.lines) != 2 {
		t.Fatalf("first cache build failed: %q %#v %v", firstRevision, first, err)
	}
	secondRevision, second, err := cache.getOrBuild(context.Background(), key, 4, time.Minute, func() ([]string, error) {
		builds++
		return []string{"wrong"}, nil
	})
	if err != nil || secondRevision != firstRevision || strings.Join(second.lines, ",") != "complete,view" || builds != 1 {
		t.Fatalf("same identity did not reuse the complete view: rev=%s first=%s builds=%d err=%v", secondRevision, firstRevision, builds, err)
	}
	otherPrincipal := key
	otherPrincipal.principal = "other"
	otherRevision, _, err := cache.getOrBuild(context.Background(), otherPrincipal, 4, time.Minute, build)
	if err != nil || otherRevision == firstRevision || builds != 2 {
		t.Fatalf("cache crossed principal boundary: rev=%s builds=%d err=%v", otherRevision, builds, err)
	}
	changedHeads := key
	changedHeads.fingerprint = "changed-head-set"
	changedRevision, _, err := cache.getOrBuild(context.Background(), changedHeads, 4, time.Minute, build)
	if err != nil || changedRevision == firstRevision || builds != 3 {
		t.Fatalf("changed immutable Head set did not miss cache: rev=%s builds=%d err=%v", changedRevision, builds, err)
	}
}

type cacheWaitContext struct {
	context.Context
	waiting chan struct{}
	once    sync.Once
}

func (c *cacheWaitContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.waiting) })
	return c.Context.Done()
}

func TestPreviewCacheCoalescesConcurrentColdBuilds(t *testing.T) {
	cache := &previewCache{}
	key := previewCacheKey{principal: "admin", fingerprint: "concurrent-head-set"}
	var builds atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	build := func() ([]string, error) {
		if builds.Add(1) == 1 {
			close(started)
		}
		<-release
		return []string{"one-complete-view"}, nil
	}
	type result struct {
		revision string
		entry    previewCacheEntry
		err      error
	}
	results := make(chan result, 2)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		rev, entry, err := cache.getOrBuild(context.Background(), key, 4, time.Minute, build)
		results <- result{revision: rev, entry: entry, err: err}
	}()
	<-started
	waiterCtx := &cacheWaitContext{Context: context.Background(), waiting: make(chan struct{})}
	wg.Add(1)
	go func() {
		defer wg.Done()
		rev, entry, err := cache.getOrBuild(waiterCtx, key, 4, time.Minute, build)
		results <- result{revision: rev, entry: entry, err: err}
	}()
	<-waiterCtx.waiting
	close(release)
	wg.Wait()
	close(results)
	var revision string
	for item := range results {
		if item.err != nil || len(item.entry.lines) != 1 {
			t.Fatalf("shared cold build failed: %#v", item)
		}
		if revision == "" {
			revision = item.revision
		} else if item.revision != revision {
			t.Fatalf("concurrent callers received different revisions: %s != %s", item.revision, revision)
		}
	}
	if builds.Load() != 1 {
		t.Fatalf("same identity cold-built %d times", builds.Load())
	}
}

func TestPreviewHeadFingerprintIsOrderIndependentAndTracksAllIdentityFields(t *testing.T) {
	a := kernel.EvolutionRefItem{Name: "main", State: "commit/a"}
	b := kernel.EvolutionRefItem{Name: "vlog", State: "commit/b"}
	first, err := previewHeadFingerprint("main", []kernel.EvolutionRefItem{a, b})
	if err != nil {
		t.Fatal(err)
	}
	reordered, err := previewHeadFingerprint("main", []kernel.EvolutionRefItem{b, a})
	if err != nil || reordered != first {
		t.Fatalf("Branch ordering changed the fingerprint: %s %s %v", first, reordered, err)
	}
	changedHead := b
	changedHead.State = "commit/c"
	changed, err := previewHeadFingerprint("main", []kernel.EvolutionRefItem{a, changedHead})
	if err != nil || changed == first {
		t.Fatal("Branch Head change did not change fingerprint")
	}
	changed, err = previewHeadFingerprint("other", []kernel.EvolutionRefItem{a, b})
	if err != nil || changed == first {
		t.Fatal("Default Branch change did not change fingerprint")
	}
	changed, err = previewHeadFingerprint("main", []kernel.EvolutionRefItem{a})
	if err != nil || changed == first {
		t.Fatal("Branch removal did not change fingerprint")
	}
	changedName := b
	changedName.Name = "novel"
	changed, err = previewHeadFingerprint("main", []kernel.EvolutionRefItem{a, changedName})
	if err != nil || changed == first {
		t.Fatal("Branch rename did not change fingerprint")
	}
}

func TestPreviewCacheExpiredFingerprintIsRemoved(t *testing.T) {
	cache := &previewCache{
		entries:       map[string]previewCacheEntry{"expired": {expires: time.Now().Add(-time.Second), principal: "admin", fingerprint: "old"}},
		byFingerprint: map[previewCacheKey]string{{principal: "admin", fingerprint: "old"}: "expired"},
		order:         []string{"expired"},
	}
	cache.prune(time.Now())
	if len(cache.entries) != 0 || len(cache.byFingerprint) != 0 || len(cache.order) != 0 {
		t.Fatalf("expired fingerprint mapping leaked: %#v", cache)
	}
}
func TestPreviewCacheCancelledWaiterDoesNotCancelSharedBuild(t *testing.T) {
	cache := &previewCache{}
	key := previewCacheKey{principal: "admin", fingerprint: "shared-cancel-test"}
	started := make(chan struct{})
	release := make(chan struct{})
	buildResult := make(chan string, 1)
	go func() {
		revision, _, err := cache.getOrBuild(context.Background(), key, 2, time.Minute, func() ([]string, error) {
			close(started)
			<-release
			return []string{"complete"}, nil
		})
		if err != nil {
			buildResult <- "error:" + err.Error()
			return
		}
		buildResult <- revision
	}()
	<-started
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	waiterBuilds := 0
	if _, _, err := cache.getOrBuild(cancelled, key, 2, time.Minute, func() ([]string, error) {
		waiterBuilds++
		return nil, errors.New("waiter unexpectedly started a second build")
	}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled waiter did not return its own cancellation: %v", err)
	}
	if waiterBuilds != 0 {
		t.Fatalf("cancelled waiter started %d extra builds", waiterBuilds)
	}
	close(release)
	revision := <-buildResult
	if strings.HasPrefix(revision, "error:") || revision == "" {
		t.Fatalf("cancelled waiter interrupted the shared build: %s", revision)
	}
	cached, _, err := cache.getOrBuild(context.Background(), key, 2, time.Minute, func() ([]string, error) {
		t.Fatal("completed shared build was not cached")
		return nil, nil
	})
	if err != nil || cached != revision {
		t.Fatalf("shared build result was not retained: %s != %s (%v)", cached, revision, err)
	}
}

func TestPreviewCacheBuildFailureIsNotCached(t *testing.T) {
	cache := &previewCache{}
	key := previewCacheKey{principal: "admin", fingerprint: "failed-build"}
	if _, _, err := cache.getOrBuild(context.Background(), key, 2, time.Minute, func() ([]string, error) {
		return nil, errors.New("snapshot failed")
	}); err == nil {
		t.Fatal("failed Snapshot build was accepted")
	}
	revision, entry, err := cache.getOrBuild(context.Background(), key, 2, time.Minute, func() ([]string, error) {
		return []string{"complete"}, nil
	})
	if err != nil || revision == "" || len(entry.lines) != 1 {
		t.Fatalf("failed build poisoned fingerprint cache: %s %#v %v", revision, entry, err)
	}
}

func TestPreviewCacheCancelledBuilderAndPanicDoNotPoisonIdentity(t *testing.T) {
	cache := &previewCache{}
	key := previewCacheKey{principal: "admin", fingerprint: "interrupted"}
	ctx, cancel := context.WithCancel(context.Background())
	if _, _, err := cache.getOrBuild(ctx, key, 2, time.Minute, func() ([]string, error) {
		cancel()
		return []string{"not published"}, nil
	}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled build was published: %v", err)
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("build panic was unexpectedly suppressed")
			}
		}()
		_, _, _ = cache.getOrBuild(context.Background(), key, 2, time.Minute, func() ([]string, error) {
			panic("fixture panic")
		})
	}()
	if len(cache.entries) != 0 || len(cache.byFingerprint) != 0 || len(cache.builds) != 0 {
		t.Fatal("interrupted builds left cached or pending state")
	}
	retry, stop := context.WithTimeout(context.Background(), time.Second)
	defer stop()
	revision, entry, err := cache.getOrBuild(retry, key, 2, time.Minute, func() ([]string, error) {
		return []string{"complete"}, nil
	})
	if err != nil || revision == "" || len(entry.lines) != 1 || entry.lines[0] != "complete" {
		t.Fatalf("retry after interrupted build failed: %s %#v %v", revision, entry, err)
	}
}
