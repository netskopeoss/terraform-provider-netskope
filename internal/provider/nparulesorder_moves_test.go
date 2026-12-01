package provider

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/netskopeoss/terraform-provider-netskope/internal/sdk/models/shared"
)

// applyMoves simulates the API: each "top" PATCH puts the rule above everything else.
func applyMoves(live, moves []string) []string {
	out := append([]string(nil), live...)
	for i := len(moves) - 1; i >= 0; i-- {
		id := moves[i]
		rest := make([]string, 0, len(out))
		for _, v := range out {
			if v != id {
				rest = append(rest, v)
			}
		}
		out = append([]string{id}, rest...)
	}
	return out
}

func TestComputeTopMoves(t *testing.T) {
	tests := []struct {
		name    string
		live    []string
		desired []string
		want    []string
	}{
		{"already ordered", []string{"a", "b", "c"}, []string{"a", "b", "c"}, nil},
		{"single rule", []string{"a"}, []string{"a"}, nil},
		{"empty", nil, nil, nil},
		{"last rule moved to top", []string{"a", "b", "c"}, []string{"c", "a", "b"}, []string{"c"}},
		{"middle rule moved to top", []string{"a", "b", "c", "d"}, []string{"c", "a", "b", "d"}, []string{"c"}},
		{"first rule moved to bottom", []string{"a", "b", "c"}, []string{"b", "c", "a"}, []string{"b", "c"}},
		{"fully reversed", []string{"a", "b", "c"}, []string{"c", "b", "a"}, []string{"c", "b"}},
		{"two swapped", []string{"a", "b", "c"}, []string{"b", "a", "c"}, []string{"b"}},
		{"live missing a rule", []string{"a", "c"}, []string{"a", "b", "c"}, []string{"a", "b", "c"}},
		{"live has different rule", []string{"a", "b", "x"}, []string{"a", "b", "c"}, []string{"a", "b", "c"}},
		{"duplicate in desired", []string{"a", "b", "b"}, []string{"a", "b", "b"}, []string{"a", "b", "b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := computeTopMoves(tt.live, tt.desired)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("computeTopMoves(%v, %v) = %v, want %v", tt.live, tt.desired, got, tt.want)
			}
		})
	}
}

// Applying the returned moves with "top" semantics must always reach the desired order.
func TestComputeTopMoves_ConvergesForAllPermutations(t *testing.T) {
	ids := []string{"a", "b", "c", "d", "e"}
	var perms [][]string
	var gen func(cur, rest []string)
	gen = func(cur, rest []string) {
		if len(rest) == 0 {
			perms = append(perms, append([]string(nil), cur...))
			return
		}
		for i := range rest {
			next := append(append([]string(nil), rest[:i]...), rest[i+1:]...)
			gen(append(cur, rest[i]), next)
		}
	}
	gen(nil, ids)

	for _, live := range perms {
		for _, desired := range perms {
			moves := computeTopMoves(live, desired)
			if got := applyMoves(live, moves); !reflect.DeepEqual(got, desired) {
				t.Fatalf("live=%v desired=%v moves=%v -> %v", live, desired, moves, got)
			}
			if len(moves) > len(desired) {
				t.Fatalf("more moves than rules: live=%v desired=%v moves=%v", live, desired, moves)
			}
		}
	}
}

// Removing an ID from rule_ids (issue 125): the API list still contains the
// removed rule, but the managed view of it must need zero moves.
func TestFilterManaged_RemovedIDNeedsNoMoves(t *testing.T) {
	apiOrder := []string{"a", "b", "c", "d", "x"} // x is unmanaged, c was just removed
	desired := []string{"a", "b", "d"}

	live := filterManaged(apiOrder, desired)
	if want := []string{"a", "b", "d"}; !reflect.DeepEqual(live, want) {
		t.Fatalf("filterManaged = %v, want %v", live, want)
	}
	if moves := computeTopMoves(live, desired); moves != nil {
		t.Fatalf("computeTopMoves = %v, want no moves", moves)
	}
}

// applyAnchoredMoves simulates the API: each move takes the rule out of the
// list and puts it directly before or after its anchor.
func applyAnchoredMoves(t *testing.T, list []string, moves []anchoredMove) []string {
	t.Helper()
	out := append([]string(nil), list...)
	for _, m := range moves {
		rest := make([]string, 0, len(out))
		for _, v := range out {
			if v != m.ID {
				rest = append(rest, v)
			}
		}
		at := -1
		for i, v := range rest {
			if v == m.Anchor {
				at = i
				break
			}
		}
		if at < 0 {
			t.Fatalf("anchor %q not in list %v", m.Anchor, rest)
		}
		if m.Order == shared.OrderAfter {
			at++
		}
		out = append(append(append([]string(nil), rest[:at]...), m.ID), rest[at:]...)
	}
	return out
}

func permutations(ids []string) [][]string {
	var perms [][]string
	var gen func(cur, rest []string)
	gen = func(cur, rest []string) {
		if len(rest) == 0 {
			perms = append(perms, append([]string(nil), cur...))
			return
		}
		for i := range rest {
			next := append(append([]string(nil), rest[:i]...), rest[i+1:]...)
			gen(append(cur, rest[i]), next)
		}
	}
	gen(nil, ids)
	return perms
}

func TestComputeAnchoredMoves(t *testing.T) {
	tests := []struct {
		name    string
		live    []string
		desired []string
		want    []anchoredMove
	}{
		{"already ordered", []string{"a", "b", "c"}, []string{"a", "b", "c"}, nil},
		{"single rule", []string{"a"}, []string{"a"}, nil},
		{"last rule moved to top", []string{"a", "b", "c"}, []string{"c", "a", "b"},
			[]anchoredMove{{"c", shared.OrderBefore, "a"}}},
		{"first rule moved to bottom", []string{"a", "b", "c"}, []string{"b", "c", "a"},
			[]anchoredMove{{"a", shared.OrderAfter, "c"}}},
		{"new rule at bottom inserted mid-list", []string{"a", "b", "c", "n"}, []string{"a", "n", "b", "c"},
			[]anchoredMove{{"n", shared.OrderBefore, "b"}}},
		{"two tail rules keep their order", []string{"x", "y", "a", "b", "c"}, []string{"a", "b", "c", "x", "y"},
			[]anchoredMove{{"y", shared.OrderAfter, "c"}, {"x", shared.OrderAfter, "c"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := computeAnchoredMoves(tt.live, tt.desired)
			if !ok {
				t.Fatalf("computeAnchoredMoves(%v, %v) not ok", tt.live, tt.desired)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("computeAnchoredMoves(%v, %v) = %v, want %v", tt.live, tt.desired, got, tt.want)
			}
		})
	}
}

func TestComputeAnchoredMoves_NotOKWhenSetsDiffer(t *testing.T) {
	cases := [][2][]string{
		{{"a", "c"}, {"a", "b", "c"}},      // a rule is not listed yet
		{{"a", "b", "x"}, {"a", "b", "c"}}, // live has a different rule
		{{"a", "b", "b"}, {"a", "b", "b"}}, // duplicate in desired
	}
	for _, c := range cases {
		if _, ok := computeAnchoredMoves(c[0], c[1]); ok {
			t.Fatalf("computeAnchoredMoves(%v, %v) ok, want fallback", c[0], c[1])
		}
	}
}

// For every live/desired pair, applying the moves to a list that also holds
// unmanaged rules must reach desired order, move the minimum number of rules
// (len - longest already-ordered subsequence), and never use a moved rule as
// an anchor.
func TestComputeAnchoredMoves_ConvergesForAllPermutations(t *testing.T) {
	perms := permutations([]string{"a", "b", "c", "d", "e"})
	for _, live := range perms {
		// Interleave unmanaged rules u1, u2 into the live list.
		list := append([]string{"u1"}, live[:2]...)
		list = append(list, "u2")
		list = append(list, live[2:]...)

		for _, desired := range perms {
			moves, ok := computeAnchoredMoves(live, desired)
			if !ok {
				t.Fatalf("not ok: live=%v desired=%v", live, desired)
			}
			got := filterManaged(applyAnchoredMoves(t, list, moves), desired)
			if !reflect.DeepEqual(got, desired) {
				t.Fatalf("live=%v desired=%v moves=%v -> %v", live, desired, moves, got)
			}

			pos := map[string]int{}
			for i, id := range live {
				pos[id] = i
			}
			seq := make([]int, len(desired))
			for i, id := range desired {
				seq[i] = pos[id]
			}
			kept := 0
			for _, k := range longestIncreasing(seq) {
				if k {
					kept++
				}
			}
			if len(moves) != len(desired)-kept {
				t.Fatalf("live=%v desired=%v: %d moves, want %d", live, desired, len(moves), len(desired)-kept)
			}

			moved := map[string]bool{}
			for _, m := range moves {
				moved[m.ID] = true
			}
			for _, m := range moves {
				if moved[m.Anchor] {
					t.Fatalf("live=%v desired=%v: move %v anchors on a moved rule", live, desired, m)
				}
			}
		}
	}
}

// Issue 125 (reopened): 232 ordered rules plus 48 new rules created at the
// bottom and inserted throughout rule_ids. Only the 48 new rules should move.
func TestComputeAnchoredMoves_NewRulesInsertedMidList(t *testing.T) {
	const base, added = 232, 48
	var old, newIDs []string
	for i := 0; i < base; i++ {
		old = append(old, fmt.Sprintf("o%03d", i))
	}
	for j := 0; j < added; j++ {
		newIDs = append(newIDs, fmt.Sprintf("n%03d", j))
	}

	// Desired: new rule j right after old rule slot(j), spread evenly.
	var desired []string
	j := 0
	for i, id := range old {
		desired = append(desired, id)
		for j < added && (j+1)*base/(added+1)-1 == i {
			desired = append(desired, newIDs[j])
			j++
		}
	}
	live := append(append([]string(nil), old...), newIDs...)

	moves, ok := computeAnchoredMoves(live, desired)
	if !ok {
		t.Fatal("not ok")
	}
	if len(moves) != added {
		t.Fatalf("%d moves, want %d", len(moves), added)
	}
	if got := applyAnchoredMoves(t, live, moves); !reflect.DeepEqual(got, desired) {
		t.Fatal("moves did not reach desired order")
	}
	if top := computeTopMoves(live, desired); len(top) <= added {
		t.Fatalf("expected the top strategy to need more than %d moves here, got %d", added, len(top))
	}
}

func TestSingleGroup(t *testing.T) {
	tests := []struct {
		name   string
		groups map[string]string
		want   bool
	}{
		{"empty", nil, true},
		{"one group", map[string]string{"a": "g1", "b": "g1"}, true},
		{"two groups", map[string]string{"a": "g1", "b": "g2"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := singleGroup(tt.groups); got != tt.want {
				t.Fatalf("singleGroup(%v) = %v, want %v", tt.groups, got, tt.want)
			}
		})
	}
}

func TestFilterManaged(t *testing.T) {
	tests := []struct {
		name     string
		apiOrder []string
		managed  []string
		want     []string
	}{
		{"keeps api order, not managed order", []string{"a", "b", "c"}, []string{"c", "a"}, []string{"a", "c"}},
		{"drops unmanaged", []string{"x", "a", "y", "b"}, []string{"a", "b"}, []string{"a", "b"}},
		{"managed rule missing from api", []string{"a", "c"}, []string{"a", "b", "c"}, []string{"a", "c"}},
		{"nothing managed", []string{"a", "b"}, nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := filterManaged(tt.apiOrder, tt.managed); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("filterManaged(%v, %v) = %v, want %v", tt.apiOrder, tt.managed, got, tt.want)
			}
		})
	}
}
