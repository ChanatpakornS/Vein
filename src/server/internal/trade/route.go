package trade

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
)

// Route returns who a decision about a shift of unit unitID goes to
// (AC-33, AC-34): of holders, the people whose assignment is at unitID, or
// else at its nearest ancestor that has one, leaving out exclude, such as
// the shift's holder and the picked requester, who cannot decide it. An Org
// Admin assignment makes no level. When no level has anyone left, the
// decision goes to the Org Admins whose assignment covers unitID, again
// leaving out exclude. It returns each person once, ordered by ID; none
// when no one is left at all. IDs compare in any case, as UUIDs do. A unit
// tree does not hold returns an error wrapping org.ErrUnknownUnit.
func Route(tree *org.Tree, holders []rbac.Holder, unitID string, exclude ...string) ([]string, error) {
	u, ok := tree.Unit(strings.ToLower(unitID))
	if !ok {
		return nil, fmt.Errorf("route: %w: %q", org.ErrUnknownUnit, unitID)
	}
	left := func(h rbac.Holder) bool {
		return !slices.ContainsFunc(exclude, func(id string) bool { return strings.EqualFold(id, h.PersonID) })
	}
	for {
		var at []string
		for _, h := range holders {
			if !h.OrgAdmin && strings.EqualFold(h.UnitID, u.ID) && left(h) {
				at = append(at, strings.ToLower(h.PersonID))
			}
		}
		if len(at) > 0 {
			return unique(at), nil
		}
		if u.ParentID == "" {
			break
		}
		// org.NewTree checked that every parent is in the tree.
		u, _ = tree.Unit(u.ParentID)
	}
	var admins []string
	for _, h := range holders {
		if !h.OrgAdmin || !left(h) {
			continue
		}
		covers, err := tree.Contains(strings.ToLower(h.UnitID), strings.ToLower(unitID))
		if err != nil {
			continue // an assignment at a unit the tree does not hold covers nothing
		}
		if covers {
			admins = append(admins, strings.ToLower(h.PersonID))
		}
	}
	return unique(admins), nil
}

// unique returns ids sorted, each once.
func unique(ids []string) []string {
	slices.Sort(ids)
	return slices.Compact(ids)
}

// Approvers returns who decides a trade of a shift of unit unitID, as
// Route does, from the holders of trade.approve in the organisation tx is
// scoped to (AC-33, AC-34).
func Approvers(ctx context.Context, tx pgx.Tx, tree *org.Tree, unitID string, exclude ...string) ([]string, error) {
	return routeBy(ctx, tx, tree, rbac.ApproveTrade, unitID, exclude...)
}

// routeBy routes as Route does, from the holders of permission p.
func routeBy(ctx context.Context, tx pgx.Tx, tree *org.Tree, p rbac.Permission, unitID string, exclude ...string) ([]string, error) {
	holders, err := rbac.HoldersOf(ctx, tx, p)
	if err != nil {
		return nil, err
	}
	return Route(tree, holders, unitID, exclude...)
}
