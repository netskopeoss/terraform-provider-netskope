package provider_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/netskopeoss/terraform-provider-netskope/internal/provider/testutil"
	"github.com/netskopeoss/terraform-provider-netskope/internal/sdk/models/operations"
	"github.com/netskopeoss/terraform-provider-netskope/internal/sdk/models/shared"
)

// Every test here asserts the LIVE order on the tenant via checkNPARulesLiveOrder
// (ListNPARules), not just rule_ids in state, and ends with an empty-plan step in a
// fresh provider process. The order resource's own convergence loop reports failure
// only when it cannot converge; these checks catch the case where it converges to the
// wrong order or where a later refresh would disagree.

// TestAccNPARulesOrder_basic verifies that the rules_order resource
// correctly positions three rules: A before B before C.
func TestAccNPARulesOrder_basic(t *testing.T) {
	rName := fmt.Sprintf("%s-%s", testutil.ResourcePrefix, acctest.RandString(8))
	vars := config.Variables{
		"name": config.StringVariable(rName),
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testutil.PreCheck(t) },
		ProtoV6ProviderFactories: testutil.ProtoV6ProviderFactories,
		CheckDestroy:             testutil.CheckResourceDestroy("netskope_npa_rules"),
		Steps: []resource.TestStep{
			{
				ConfigDirectory: config.TestNameDirectory(),
				ConfigVariables: vars,
				Check: resource.ComposeAggregateTestCheckFunc(
					testutil.CheckResourceExists("netskope_npa_rules.rule_a"),
					testutil.CheckResourceExists("netskope_npa_rules.rule_b"),
					testutil.CheckResourceExists("netskope_npa_rules.rule_c"),
					resource.TestCheckResourceAttrSet("netskope_npa_rules_order.test", "id"),
					resource.TestCheckResourceAttr("netskope_npa_rules_order.test", "rule_ids.#", "3"),
					checkNPARulesLiveOrder("netskope_npa_rules.rule_a", "netskope_npa_rules.rule_b", "netskope_npa_rules.rule_c"),
				),
			},
			{
				ConfigDirectory: config.TestNameDirectory(),
				ConfigVariables: vars,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

// TestAccNPARulesOrder_reorder verifies that changing the rule_ids list
// actually repositions the rules on the tenant. Step 1 creates A,B,C order,
// step 2 changes to C,A,B order, step 3 must plan empty.
func TestAccNPARulesOrder_reorder(t *testing.T) {
	rName := fmt.Sprintf("%s-%s", testutil.ResourcePrefix, acctest.RandString(8))
	vars := config.Variables{
		"name": config.StringVariable(rName),
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testutil.PreCheck(t) },
		ProtoV6ProviderFactories: testutil.ProtoV6ProviderFactories,
		CheckDestroy:             testutil.CheckResourceDestroy("netskope_npa_rules"),
		Steps: []resource.TestStep{
			// Step 1: Create with order A, B, C
			{
				ConfigDirectory: config.TestStepDirectory(),
				ConfigVariables: vars,
				Check: resource.ComposeAggregateTestCheckFunc(
					testutil.CheckResourceExists("netskope_npa_rules.rule_a"),
					testutil.CheckResourceExists("netskope_npa_rules.rule_b"),
					testutil.CheckResourceExists("netskope_npa_rules.rule_c"),
					checkNPARulesLiveOrder("netskope_npa_rules.rule_a", "netskope_npa_rules.rule_b", "netskope_npa_rules.rule_c"),
				),
			},
			// Step 2: Reorder to C, A, B
			{
				ConfigDirectory: config.TestStepDirectory(),
				ConfigVariables: vars,
				Check: resource.ComposeAggregateTestCheckFunc(
					testutil.CheckResourceExists("netskope_npa_rules.rule_a"),
					testutil.CheckResourceExists("netskope_npa_rules.rule_b"),
					testutil.CheckResourceExists("netskope_npa_rules.rule_c"),
					checkNPARulesLiveOrder("netskope_npa_rules.rule_c", "netskope_npa_rules.rule_a", "netskope_npa_rules.rule_b"),
				),
			},
			// Step 3: same config — must plan empty in a fresh process.
			{
				ConfigDirectory: config.TestStepDirectory(),
				ConfigVariables: vars,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

// TestAccNPARulesOrder_removeRule is a regression test for issue #125: removing
// an ID from rule_ids must leave the remaining rules in order without having to
// re-position all of them.
// Step 1 creates A,B,C in order A,B,C. Step 2 removes B from rule_ids while the
// rule itself still exists. Step 3 also removes rule B's resource. Step 4 must
// plan empty. Live order of A then C is asserted at every step.
func TestAccNPARulesOrder_removeRule(t *testing.T) {
	rName := fmt.Sprintf("%s-%s", testutil.ResourcePrefix, acctest.RandString(8))
	vars := config.Variables{
		"name": config.StringVariable(rName),
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testutil.PreCheck(t) },
		ProtoV6ProviderFactories: testutil.ProtoV6ProviderFactories,
		CheckDestroy:             testutil.CheckResourceDestroy("netskope_npa_rules"),
		Steps: []resource.TestStep{
			// Step 1: Create with order A, B, C
			{
				ConfigDirectory: config.TestStepDirectory(),
				ConfigVariables: vars,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("netskope_npa_rules_order.test", "rule_ids.#", "3"),
					resource.TestCheckResourceAttrPair("netskope_npa_rules_order.test", "rule_ids.0", "netskope_npa_rules.rule_a", "id"),
					resource.TestCheckResourceAttrPair("netskope_npa_rules_order.test", "rule_ids.1", "netskope_npa_rules.rule_b", "id"),
					resource.TestCheckResourceAttrPair("netskope_npa_rules_order.test", "rule_ids.2", "netskope_npa_rules.rule_c", "id"),
					checkNPARulesLiveOrder("netskope_npa_rules.rule_a", "netskope_npa_rules.rule_b", "netskope_npa_rules.rule_c"),
				),
			},
			// Step 2: Remove B from rule_ids; remaining order must be A, C (B unmanaged, still exists)
			{
				ConfigDirectory: config.TestStepDirectory(),
				ConfigVariables: vars,
				Check: resource.ComposeAggregateTestCheckFunc(
					testutil.CheckResourceExists("netskope_npa_rules.rule_b"),
					resource.TestCheckResourceAttr("netskope_npa_rules_order.test", "rule_ids.#", "2"),
					resource.TestCheckResourceAttrPair("netskope_npa_rules_order.test", "rule_ids.0", "netskope_npa_rules.rule_a", "id"),
					resource.TestCheckResourceAttrPair("netskope_npa_rules_order.test", "rule_ids.1", "netskope_npa_rules.rule_c", "id"),
					checkNPARulesLiveOrder("netskope_npa_rules.rule_a", "netskope_npa_rules.rule_c"),
				),
			},
			// Step 3: Remove rule B itself; order is unchanged
			{
				ConfigDirectory: config.TestStepDirectory(),
				ConfigVariables: vars,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("netskope_npa_rules_order.test", "rule_ids.#", "2"),
					resource.TestCheckResourceAttrPair("netskope_npa_rules_order.test", "rule_ids.0", "netskope_npa_rules.rule_a", "id"),
					resource.TestCheckResourceAttrPair("netskope_npa_rules_order.test", "rule_ids.1", "netskope_npa_rules.rule_c", "id"),
					checkNPARulesLiveOrder("netskope_npa_rules.rule_a", "netskope_npa_rules.rule_c"),
				),
			},
			// Step 4: same config — must plan empty.
			{
				ConfigDirectory: config.TestStepDirectory(),
				ConfigVariables: vars,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

// TestAccNPARulesOrder_detectsOutOfBandReorder verifies that an out-of-band reorder
// is detected on the next plan and corrected on apply (#129 P3). Steps:
//  1. Create A,B,C in managed order; assert live order A,B,C.
//  2. PreConfig PATCHes rule C to top via the SDK (simulating an out-of-band change).
//     The pre-apply plan must show netskope_npa_rules_order.test as an update.
//     After apply, live order must be A,B,C again.
//  3. Same config — plan must be empty.
func TestAccNPARulesOrder_detectsOutOfBandReorder(t *testing.T) {
	rName := fmt.Sprintf("%s-%s", testutil.ResourcePrefix, acctest.RandString(8))
	vars := config.Variables{
		"name": config.StringVariable(rName),
	}
	var ruleCID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testutil.PreCheck(t) },
		ProtoV6ProviderFactories: testutil.ProtoV6ProviderFactories,
		CheckDestroy:             testutil.CheckResourceDestroy("netskope_npa_rules"),
		Steps: []resource.TestStep{
			{
				ConfigDirectory: config.TestStepDirectory(),
				ConfigVariables: vars,
				Check: resource.ComposeAggregateTestCheckFunc(
					testutil.CheckResourceExists("netskope_npa_rules.rule_a"),
					testutil.CheckResourceExists("netskope_npa_rules.rule_b"),
					testutil.CheckResourceExists("netskope_npa_rules.rule_c"),
					resource.TestCheckResourceAttrWith("netskope_npa_rules.rule_c", "id", func(v string) error {
						ruleCID = v
						return nil
					}),
					checkNPARulesLiveOrder("netskope_npa_rules.rule_a", "netskope_npa_rules.rule_b", "netskope_npa_rules.rule_c"),
				),
			},
			{
				// Out-of-band: PATCH rule C to the top position, simulating what would
				// happen if an operator or another tool reordered the rules outside of
				// Terraform. The next plan must detect the drift and show an update.
				ConfigDirectory: config.TestStepDirectory(),
				ConfigVariables: vars,
				PreConfig: func() {
					if ruleCID == "" {
						t.Fatal("rule_c ID was not captured in step 1")
					}
					client, err := newTestSDKClient()
					if err != nil {
						t.Fatalf("newTestSDKClient: %v", err)
					}
					order := shared.OrderTop
					res, err := client.UpdateNPARules(context.Background(), operations.UpdateNPARulesRequest{
						ID: ruleCID,
						NpaPolicyRequest: shared.NpaPolicyRequest{
							RuleOrder: &shared.RuleOrder{
								Order: &order,
							},
						},
					})
					if err != nil {
						t.Fatalf("out-of-band PATCH rule_c to top: %v", err)
					}
					if res.StatusCode != 200 {
						t.Fatalf("out-of-band PATCH rule_c to top: status %d", res.StatusCode)
					}
				},
				// The plan must show an update to restore the managed order.
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("netskope_npa_rules_order.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					checkNPARulesLiveOrder("netskope_npa_rules.rule_a", "netskope_npa_rules.rule_b", "netskope_npa_rules.rule_c"),
				),
			},
			{
				ConfigDirectory: config.TestStepDirectory(),
				ConfigVariables: vars,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

// TestAccNPARulesOrder_insertMidList is a regression test for issue #125 (reopened):
// inserting new rules mid-list must move only the new rules, using anchored
// before/after PATCHes, instead of moving almost every rule to the top. The
// rules are in the Default policy group, where anchored moves are accepted.
// Step 1 creates A..F in order, plus an unmanaged rule U placed after B.
// Step 2 creates N1 and N2 (at the bottom) and sets rule_ids to
// A, B, N1, C, D, E, N2, F. Exactly 2 anchored PATCHes are expected, none to
// the top, and A..E and U are never PATCHed. Step 3 must plan empty.
func TestAccNPARulesOrder_insertMidList(t *testing.T) {
	rName := fmt.Sprintf("%s-%s", testutil.ResourcePrefix, acctest.RandString(8))
	vars := config.Variables{
		"name": config.StringVariable(rName),
	}
	spy := installOrderPatchSpy()
	rule := func(k string) string { return "netskope_npa_rules.rule_" + k }

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testutil.PreCheck(t) },
		ProtoV6ProviderFactories: testutil.ProtoV6ProviderFactories,
		CheckDestroy:             testutil.CheckResourceDestroy("netskope_npa_rules"),
		Steps: []resource.TestStep{
			// Step 1: A..F in order, U unmanaged after B
			{
				ConfigDirectory: config.TestStepDirectory(),
				ConfigVariables: vars,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("netskope_npa_rules_order.test", "rule_ids.#", "6"),
					checkNPARulesLiveOrder(rule("a"), rule("b"), rule("c"), rule("d"), rule("e"), rule("f")),
					checkNPARulesLiveOrder(rule("b"), rule("unmanaged"), rule("c")),
				),
			},
			// Step 2: insert N1 and N2 mid-list
			{
				ConfigDirectory: config.TestStepDirectory(),
				ConfigVariables: vars,
				PreConfig:       spy.reset,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("netskope_npa_rules_order.test", "rule_ids.#", "8"),
					checkNPARulesLiveOrder(rule("a"), rule("b"), rule("n1"), rule("c"), rule("d"), rule("e"), rule("n2"), rule("f")),
					// N1 is placed directly before C, so U stays between B and N1.
					checkNPARulesLiveOrder(rule("b"), rule("unmanaged"), rule("n1"), rule("c")),
					spy.check(2, 2, false, rule("a"), rule("b"), rule("c"), rule("d"), rule("e"), rule("unmanaged")),
				),
			},
			// Step 3: same config — must plan empty in a fresh process.
			{
				ConfigDirectory: config.TestStepDirectory(),
				ConfigVariables: vars,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

// TestAccNPARulesOrder_customGroupsFallBack verifies the fallback for rules in
// custom policy groups. Anchored PATCHes are sent without group_id, which the
// API rejects for rules outside the Default group, so the order resource must
// fall back to moving rules to the top and still reach the requested order.
// (Top moves keep each rule in its own group; verified on bespin 2026-12-08 by
// checking which group refused deletion afterwards. The API does not return a
// rule's group, so the test cannot assert it directly.)
// Step 1 creates A0, A1, A2 in group 1 and B0, B1 in group 2. Step 2 inserts
// A_NEW after A0: at most one anchored PATCH (the rejected first try) and at
// least one top PATCH are expected. Step 3 must plan empty.
func TestAccNPARulesOrder_customGroupsFallBack(t *testing.T) {
	rName := fmt.Sprintf("%s-%s", testutil.ResourcePrefix, acctest.RandString(8))
	vars := config.Variables{
		"name": config.StringVariable(rName),
	}
	spy := installOrderPatchSpy()
	rule := func(k string) string { return "netskope_npa_rules.rule_" + k }

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testutil.PreCheck(t) },
		ProtoV6ProviderFactories: testutil.ProtoV6ProviderFactories,
		CheckDestroy:             testutil.CheckResourceDestroy("netskope_npa_rules"),
		Steps: []resource.TestStep{
			// Step 1: A0, A1, A2 (group 1), B0, B1 (group 2)
			{
				ConfigDirectory: config.TestStepDirectory(),
				ConfigVariables: vars,
				Check: resource.ComposeAggregateTestCheckFunc(
					checkNPARulesLiveOrder(rule("a0"), rule("a1"), rule("a2"), rule("b0"), rule("b1")),
				),
			},
			// Step 2: insert A_NEW after A0
			{
				ConfigDirectory: config.TestStepDirectory(),
				ConfigVariables: vars,
				PreConfig:       spy.reset,
				Check: resource.ComposeAggregateTestCheckFunc(
					checkNPARulesLiveOrder(rule("a0"), rule("a_new"), rule("a1"), rule("a2"), rule("b0"), rule("b1")),
					spy.check(0, 1, true),
				),
			},
			// Step 3: same config — must plan empty in a fresh process.
			{
				ConfigDirectory: config.TestStepDirectory(),
				ConfigVariables: vars,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

// orderPatch is one order-only PATCH (rule_order without rule_data) sent to
// /policy/npa/rules/{id}, as sent by netskope_npa_rules_order.
type orderPatch struct {
	RuleID string
	Order  string
}

// orderPatchSpy wraps http.DefaultTransport and records order-only PATCHes.
// The provider builds its HTTP client on http.DefaultTransport when it is
// configured, and acceptance tests run the provider in-process, so the spy sees
// every request the order resource sends. Checks only look at PATCHes for the
// rules in the current test's state, so other traffic is ignored.
type orderPatchSpy struct {
	mu      sync.Mutex
	next    http.RoundTripper
	patches []orderPatch
}

var (
	orderSpyOnce sync.Once
	orderSpy     *orderPatchSpy
)

// installOrderPatchSpy installs the spy once for the test binary and returns it.
func installOrderPatchSpy() *orderPatchSpy {
	orderSpyOnce.Do(func() {
		orderSpy = &orderPatchSpy{next: http.DefaultTransport}
		http.DefaultTransport = orderSpy
	})
	return orderSpy
}

func (s *orderPatchSpy) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodPatch || !strings.Contains(req.URL.Path, "/policy/npa/rules/") || req.Body == nil {
		return s.next.RoundTrip(req)
	}

	body, err := io.ReadAll(req.Body)
	req.Body.Close()
	if err != nil {
		return nil, err
	}
	out := req.Clone(req.Context())
	out.Body = io.NopCloser(bytes.NewReader(body))
	out.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil }

	var payload struct {
		RuleData  json.RawMessage `json:"rule_data"`
		RuleOrder *struct {
			Order string `json:"order"`
		} `json:"rule_order"`
	}
	if json.Unmarshal(body, &payload) == nil && payload.RuleOrder != nil && payload.RuleData == nil {
		s.mu.Lock()
		s.patches = append(s.patches, orderPatch{RuleID: path.Base(req.URL.Path), Order: payload.RuleOrder.Order})
		s.mu.Unlock()
	}
	return s.next.RoundTrip(out)
}

// reset clears the recorded PATCHes. Use it as a step's PreConfig.
func (s *orderPatchSpy) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.patches = nil
}

// check asserts the order-only PATCHes recorded since the last reset for the
// netskope_npa_rules in state: between minAnchored and maxAnchored
// before/after PATCHes, top PATCHes only if wantTop (and then at least one),
// and none at all for the rules in notMoved.
func (s *orderPatchSpy) check(minAnchored, maxAnchored int, wantTop bool, notMoved ...string) resource.TestCheckFunc {
	return func(st *terraform.State) error {
		ours := map[string]string{} // rule ID -> resource name
		for name, rs := range st.RootModule().Resources {
			if rs.Type == "netskope_npa_rules" {
				ours[rs.Primary.ID] = name
			}
		}
		frozen := map[string]bool{}
		for _, name := range notMoved {
			rs := st.RootModule().Resources[name]
			if rs == nil {
				return fmt.Errorf("resource %s not found in state", name)
			}
			frozen[rs.Primary.ID] = true
		}

		s.mu.Lock()
		patches := append([]orderPatch(nil), s.patches...)
		s.mu.Unlock()

		anchored, top := 0, 0
		var seen []string
		for _, p := range patches {
			name, ok := ours[p.RuleID]
			if !ok {
				continue
			}
			seen = append(seen, fmt.Sprintf("%s:%s", name, p.Order))
			if frozen[p.RuleID] {
				return fmt.Errorf("%s (id=%s) was PATCHed (%s) but should not have moved; PATCHes: %v", name, p.RuleID, p.Order, seen)
			}
			switch p.Order {
			case "before", "after":
				anchored++
			case "top":
				top++
			}
		}

		if anchored < minAnchored || anchored > maxAnchored {
			return fmt.Errorf("got %d anchored (before/after) PATCHes, want %d to %d; PATCHes: %v", anchored, minAnchored, maxAnchored, seen)
		}
		if !wantTop && top > 0 {
			return fmt.Errorf("got %d top PATCHes, want none; PATCHes: %v", top, seen)
		}
		if wantTop && top == 0 {
			return fmt.Errorf("got no top PATCHes, want at least one; PATCHes: %v", seen)
		}
		return nil
	}
}
