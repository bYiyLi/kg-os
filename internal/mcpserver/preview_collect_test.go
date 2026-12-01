package mcpserver

import (
	"strings"
	"testing"

	"github.com/bYiyLi/kg-os/internal/kernel"
)

func TestBuildBranchSnapshotsDeduplicatesImmutableStates(t *testing.T) {
	stateA := "commit/" + strings.Repeat("a", 64)
	stateB := "commit/" + strings.Repeat("b", 64)
	branches := []kernel.EvolutionRefItem{
		{Name: "main", State: stateA},
		{Name: "vlog", State: stateA},
		{Name: "novel", State: stateB},
	}
	loads := make(map[string]int)
	consumes := make(map[string]int)
	snapshots, err := buildBranchSnapshots(branches, func(state string) (branchSnapshot, error) {
		loads[state]++
		return branchSnapshot{
			head:    state,
			domains: []previewDomain{{summary: kernel.Summary{Kind: kernel.KindDomain, Ref: "domain:Shared", Name: "Shared"}, body: "shared", sourceBytes: 5}},
		}, nil
	}, func(snapshot branchSnapshot) error {
		consumes[snapshot.head]++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshots) != 3 || loads[stateA] != 1 || loads[stateB] != 1 {
		t.Fatalf("unique immutable States were not loaded exactly once: snapshots=%d loads=%v", len(snapshots), loads)
	}
	if consumes[stateA] != 2 || consumes[stateB] != 1 {
		t.Fatalf("source budget was not charged for each rendered Branch: %v", consumes)
	}
	if snapshots[0].name != "main" || snapshots[1].name != "vlog" || snapshots[2].name != "novel" {
		t.Fatalf("Branch names were not preserved: %#v", snapshots)
	}
	if &snapshots[0].domains[0] != &snapshots[1].domains[0] {
		t.Fatal("Branches with the same Head did not share the in-memory Snapshot projection")
	}
}

func TestBuildBranchSnapshotsRejectsInvalidBranchIdentity(t *testing.T) {
	load := func(state string) (branchSnapshot, error) { return branchSnapshot{head: state}, nil }
	for _, branches := range [][]kernel.EvolutionRefItem{
		{{Name: "main", State: "branch/main"}},
		{{Name: "main", State: "commit/a"}, {Name: "main", State: "commit/b"}},
	} {
		if _, err := buildBranchSnapshots(branches, load, nil); err == nil {
			t.Errorf("invalid Branch set was accepted: %#v", branches)
		}
	}
	if _, err := buildBranchSnapshots([]kernel.EvolutionRefItem{{Name: "main", State: "commit/a"}}, func(string) (branchSnapshot, error) {
		return branchSnapshot{head: "commit/b"}, nil
	}, nil); err == nil {
		t.Fatal("Snapshot with a different immutable State was accepted")
	}
}
