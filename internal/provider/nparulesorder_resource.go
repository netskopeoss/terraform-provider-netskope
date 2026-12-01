package provider

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/netskopeoss/terraform-provider-netskope/internal/sdk"
	"github.com/netskopeoss/terraform-provider-netskope/internal/sdk/models/operations"
	"github.com/netskopeoss/terraform-provider-netskope/internal/sdk/models/shared"
)

var (
	_ resource.Resource              = &NPARulesOrderResource{}
	_ resource.ResourceWithConfigure = &NPARulesOrderResource{}
)

func NewNPARulesOrderResource() resource.Resource {
	return &NPARulesOrderResource{}
}

type NPARulesOrderResource struct {
	client *sdk.TerraformProviderNs
}

type NPARulesOrderResourceModel struct {
	RuleIDs []types.String `tfsdk:"rule_ids"`
	ID      types.String   `tfsdk:"id"`
}

func (r *NPARulesOrderResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_npa_rules_order"
}

func (r *NPARulesOrderResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: `Manages the list position of NPA policy rules.

Takes a list of rule IDs and reorders them so that the first ID in the list
appears first (top), and each subsequent ID appears after the previous one.

**Note:** NPA rules use most-specific-match evaluation. List position does not
determine which rule wins — it is for organizational purposes only.

Rules should be created separately with ` + "`netskope_npa_rules`" + ` using
` + "`rule_order = { order = \"bottom\" }`" + ` (safe default), then pass their
IDs to this resource to set the list position.`,

		Attributes: map[string]schema.Attribute{
			"rule_ids": schema.ListAttribute{
				Required:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "Ordered list of rule IDs. Position in list = display order in the Netskope UI.",
			},
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Resource identifier.",
			},
		},
	}
}

func (r *NPARulesOrderResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*sdk.TerraformProviderNs)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *sdk.TerraformProviderNs, got: %T", req.ProviderData),
		)
		return
	}
	r.client = client
}

func (r *NPARulesOrderResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data NPARulesOrderResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.applyOrder(ctx, data.RuleIDs); err != nil {
		resp.Diagnostics.AddError("Failed to set rule order", err.Error())
		return
	}

	data.ID = types.StringValue(r.computeID(data.RuleIDs))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *NPARulesOrderResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data NPARulesOrderResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Query the live rule order from the API
	liveOrder, err := r.readLiveOrder(ctx, data.RuleIDs)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read rule order from API", err.Error())
		return
	}

	// Update state with the live order — if someone reordered via UI,
	// Terraform will detect the diff and plan a correction
	if liveOrder != nil {
		data.RuleIDs = liveOrder
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// readLiveOrder queries the rules list API and returns the managed rule IDs
// in their current list order. Rules deleted out-of-band are removed.
func (r *NPARulesOrderResource) readLiveOrder(ctx context.Context, managedIDs []types.String) ([]types.String, error) {
	live, _, err := r.readLiveRules(ctx, managedIDs)
	if err != nil {
		return nil, err
	}

	var liveOrder []types.String
	for _, id := range live {
		liveOrder = append(liveOrder, types.StringValue(id))
	}
	return liveOrder, nil
}

// readLiveRules returns the managed rule IDs in their current list order,
// plus the policy group name of each managed rule.
func (r *NPARulesOrderResource) readLiveRules(ctx context.Context, managedIDs []types.String) ([]string, map[string]string, error) {
	res, err := r.client.ListNPARules(ctx, operations.ListNPARulesRequest{})
	if err != nil {
		return nil, nil, fmt.Errorf("GET rules failed: %w", err)
	}

	if res.StatusCode != 200 {
		return nil, nil, fmt.Errorf("GET rules returned %d", res.StatusCode)
	}

	if res.NpaPolicyResponse == nil {
		return nil, nil, fmt.Errorf("GET rules returned empty response")
	}

	apiOrder := make([]string, 0, len(res.NpaPolicyResponse.Data))
	groups := make(map[string]string, len(res.NpaPolicyResponse.Data))
	for _, rule := range res.NpaPolicyResponse.Data {
		if rule.ID != nil {
			apiOrder = append(apiOrder, *rule.ID)
			if rule.GroupName != nil {
				groups[*rule.ID] = *rule.GroupName
			}
		}
	}

	// Extract managed rules in their current API order
	live := filterManaged(apiOrder, stringValues(managedIDs))
	managedGroups := make(map[string]string, len(live))
	for _, id := range live {
		managedGroups[id] = groups[id]
	}
	return live, managedGroups, nil
}

// filterManaged returns the IDs from apiOrder that are in managed, keeping
// their API list order. Unmanaged rules (including one just removed from
// rule_ids) are dropped, so the result is directly comparable with desired.
func filterManaged(apiOrder, managed []string) []string {
	set := make(map[string]bool, len(managed))
	for _, id := range managed {
		set[id] = true
	}

	var out []string
	for _, id := range apiOrder {
		if set[id] {
			out = append(out, id)
		}
	}
	return out
}

func (r *NPARulesOrderResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data NPARulesOrderResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.applyOrder(ctx, data.RuleIDs); err != nil {
		resp.Diagnostics.AddError("Failed to update rule order", err.Error())
		return
	}

	data.ID = types.StringValue(r.computeID(data.RuleIDs))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *NPARulesOrderResource) Delete(_ context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
	// Deleting the order resource does not delete or reorder the rules.
}

// applyOrder brings the managed rules into the requested relative order while
// sending as few PATCHes as possible.
//
// It reads the live order first. When it already matches, nothing is sent and
// no sleeps are taken. Otherwise, when all managed rules are in one policy
// group, only the rules outside the longest already-ordered subsequence are
// moved, each placed next to a rule that is not moving (see
// computeAnchoredMoves). Rules spread over several groups, or an anchored
// PATCH that fails, fall back to moving the out-of-place prefix to the top
// (see computeTopMoves). After PATCHing, the live order is read again; that
// read doubles as the verification, and anything still out of place is moved
// on the next attempt.
// See: https://github.com/netskopeoss/terraform-provider-netskope/issues/125
func (r *NPARulesOrderResource) applyOrder(ctx context.Context, ruleIDs []types.String) error {
	if len(ruleIDs) == 0 {
		return nil
	}

	desired := make([]string, len(ruleIDs))
	for i, id := range ruleIDs {
		desired[i] = id.ValueString()
	}

	live, groups, err := r.readLiveRules(ctx, ruleIDs)
	if err != nil {
		return err
	}
	// Recently created rules may not be listed yet — the API has eventual
	// consistency. Give them a moment to settle before deciding what to move.
	if len(live) != len(desired) {
		time.Sleep(3 * time.Second)
		if live, groups, err = r.readLiveRules(ctx, ruleIDs); err != nil {
			return err
		}
	}

	const maxAttempts = 3
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if len(computeTopMoves(live, desired)) == 0 {
			return nil
		}

		anchored := false
		if singleGroup(groups) {
			if moves, ok := computeAnchoredMoves(live, desired); ok {
				anchored = true
				if err := r.patchAnchoredOrder(ctx, moves); err != nil {
					tflog.Warn(ctx, "Anchored rule reorder failed, falling back to moving rules to the top", map[string]interface{}{
						"error": err.Error(),
					})
					time.Sleep(2 * time.Second)
					if live, groups, err = r.readLiveRules(ctx, ruleIDs); err != nil {
						return err
					}
					anchored = false
				}
			}
		}
		if !anchored {
			if err := r.patchOrder(ctx, computeTopMoves(live, desired)); err != nil {
				return err
			}
		}

		// Let the new positions commit, then re-read to verify.
		time.Sleep(2 * time.Second)
		if live, groups, err = r.readLiveRules(ctx, ruleIDs); err != nil {
			return err
		}
	}

	if len(computeTopMoves(live, desired)) == 0 {
		return nil
	}
	return fmt.Errorf("rule ordering did not converge after %d attempts", maxAttempts)
}

// singleGroup reports whether every managed rule is in the same policy group.
// Anchored moves are only used then, so a rule is never placed next to a rule
// in another group.
func singleGroup(groups map[string]string) bool {
	first, seen := "", false
	for _, g := range groups {
		if !seen {
			first, seen = g, true
			continue
		}
		if g != first {
			return false
		}
	}
	return true
}

// anchoredMove places rule ID directly before or after the rule Anchor.
type anchoredMove struct {
	ID     string
	Order  shared.Order
	Anchor string
}

// computeAnchoredMoves returns the moves, in the order they must be sent, that
// bring the managed rules into desired order while moving as few rules as
// possible. live is the current relative order of the same rules.
//
// The rules in the longest subsequence of desired that is already in live
// order stay where they are; no strategy can move fewer rules. Every other
// rule is placed "before" the next unmoved rule in desired, or "after" the
// last unmoved rule when none follows. Anchors are always unmoved rules, so a
// move never references a rule whose position is still changing.
//
// ok is false when live and desired do not describe the same set of rules (a
// rule is not listed yet, or desired has duplicates); the caller then falls
// back to computeTopMoves.
func computeAnchoredMoves(live, desired []string) (moves []anchoredMove, ok bool) {
	if len(live) != len(desired) {
		return nil, false
	}
	pos := make(map[string]int, len(live))
	for i, id := range live {
		pos[id] = i
	}
	if len(pos) != len(desired) {
		return nil, false
	}
	seq := make([]int, len(desired))
	for i, id := range desired {
		p, found := pos[id]
		if !found {
			return nil, false
		}
		seq[i] = p
	}

	keep := longestIncreasing(seq)

	var tail []string
	for i, id := range desired {
		if keep[i] {
			continue
		}
		next := -1
		for j := i + 1; j < len(desired); j++ {
			if keep[j] {
				next = j
				break
			}
		}
		if next >= 0 {
			moves = append(moves, anchoredMove{ID: id, Order: shared.OrderBefore, Anchor: desired[next]})
		} else {
			tail = append(tail, id)
		}
	}

	// Rules after the last unmoved rule: each "after" that rule pushes the
	// previous ones down, so send them in reverse.
	if len(tail) > 0 {
		last := ""
		for i := len(desired) - 1; i >= 0; i-- {
			if keep[i] {
				last = desired[i]
				break
			}
		}
		for i := len(tail) - 1; i >= 0; i-- {
			moves = append(moves, anchoredMove{ID: tail[i], Order: shared.OrderAfter, Anchor: last})
		}
	}
	return moves, true
}

// longestIncreasing marks the elements of one longest strictly increasing
// subsequence of seq. seq holds distinct values.
func longestIncreasing(seq []int) []bool {
	// tails[k] is the index in seq of the smallest tail of an increasing
	// subsequence of length k+1; prev links each element to its predecessor.
	tails := make([]int, 0, len(seq))
	prev := make([]int, len(seq))
	for i, v := range seq {
		lo, hi := 0, len(tails)
		for lo < hi {
			mid := (lo + hi) / 2
			if seq[tails[mid]] < v {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		if lo > 0 {
			prev[i] = tails[lo-1]
		} else {
			prev[i] = -1
		}
		if lo == len(tails) {
			tails = append(tails, i)
		} else {
			tails[lo] = i
		}
	}

	keep := make([]bool, len(seq))
	if len(tails) == 0 {
		return keep
	}
	for i := tails[len(tails)-1]; i >= 0; i = prev[i] {
		keep[i] = true
	}
	return keep
}

// computeTopMoves returns the rule IDs that must be moved to the top, in the
// order they should be listed in desired, so that the managed rules end up in
// desired order. live is the current relative order of the same rules.
//
// A "top" PATCH puts a rule above everything else, so every rule that is not
// moved must end up below all moved ones: the unmoved rules are a suffix of
// desired. The result is therefore the prefix of desired in front of the
// longest suffix that is already in the right relative order in live.
//
// It returns nil when live already matches desired. When live and desired do
// not describe the same set of rules (a rule is not listed yet, or desired has
// duplicates) it returns all of desired, which is always a correct fallback.
func computeTopMoves(live, desired []string) []string {
	if len(desired) == 0 {
		return nil
	}
	if len(live) != len(desired) {
		return desired
	}

	pos := make(map[string]int, len(live))
	for i, id := range live {
		pos[id] = i
	}
	if len(pos) != len(desired) {
		return desired
	}
	for _, id := range desired {
		if _, ok := pos[id]; !ok {
			return desired
		}
	}

	// Walk left from the end while the rules are already in ascending live order.
	j := len(desired) - 1
	for j > 0 && pos[desired[j-1]] < pos[desired[j]] {
		j--
	}
	if j == 0 {
		return nil
	}
	return desired[:j]
}

func stringValues(vals []types.String) []string {
	out := make([]string, len(vals))
	for i, v := range vals {
		out[i] = v.ValueString()
	}
	return out
}

// patchOrder moves the given rules to the top in reverse order.
// Processing [A, B, C] in reverse: C→top, B→top (pushes C down), A→top
// (pushes B and C down). Result: A, B, C from top.
// This avoids "after" references which have eventual consistency issues.
func (r *NPARulesOrderResource) patchOrder(ctx context.Context, ids []string) error {
	order := shared.OrderTop

	// Process in reverse — each "top" pushes previous ones down
	for i := len(ids) - 1; i >= 0; i-- {
		id := ids[i]

		res, err := r.client.UpdateNPARules(ctx, operations.UpdateNPARulesRequest{
			ID: id,
			NpaPolicyRequest: shared.NpaPolicyRequest{
				RuleOrder: &shared.RuleOrder{
					Order: &order,
				},
			},
		})
		if err != nil {
			return fmt.Errorf("PATCH failed for rule %s: %w", id, err)
		}
		if res.StatusCode != 200 {
			return fmt.Errorf("PATCH rule %s returned %d", id, res.StatusCode)
		}

		// Wait for the position to commit before moving the next rule
		time.Sleep(500 * time.Millisecond)
	}

	return nil
}

// patchAnchoredOrder sends the moves from computeAnchoredMoves in order.
func (r *NPARulesOrderResource) patchAnchoredOrder(ctx context.Context, moves []anchoredMove) error {
	for _, m := range moves {
		anchorID, err := strconv.ParseInt(m.Anchor, 10, 64)
		if err != nil {
			return fmt.Errorf("anchor rule ID %q is not numeric: %w", m.Anchor, err)
		}
		order := m.Order

		res, err := r.client.UpdateNPARules(ctx, operations.UpdateNPARulesRequest{
			ID: m.ID,
			NpaPolicyRequest: shared.NpaPolicyRequest{
				RuleOrder: &shared.RuleOrder{
					Order:  &order,
					RuleID: &anchorID,
				},
			},
		})
		if err != nil {
			return fmt.Errorf("PATCH failed for rule %s (%s %s): %w", m.ID, order, m.Anchor, err)
		}
		if res.StatusCode != 200 {
			return fmt.Errorf("PATCH rule %s (%s %s) returned %d", m.ID, order, m.Anchor, res.StatusCode)
		}

		// Wait for the position to commit before moving the next rule
		time.Sleep(500 * time.Millisecond)
	}

	return nil
}

func (r *NPARulesOrderResource) computeID(ruleIDs []types.String) string {
	ids := make([]string, len(ruleIDs))
	for i, id := range ruleIDs {
		ids[i] = id.ValueString()
	}
	return fmt.Sprintf("npa-rules-order:%d", len(ids))
}
