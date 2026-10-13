package trade

import (
	"context"
	"errors"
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
// leaving out exclude. It returns each person once, ordered by ID. IDs
// compare in any case, as UUIDs do.
//
// An empty result with a nil error means nobody can decide: no one is left
// at any level and no Org Admin left covers unitID. The caller must handle
// it, by refusing the action or flagging it, rather than treat it as routed.
//
// A unitID the tree does not hold returns an error wrapping
// org.ErrUnknownUnit. An Org Admin assignment at a unit the tree does not
// hold, such as one made after the tree was read, covers nothing and is
// skipped; any other error from the tree is returned.
func Route(tree *org.Tree, holders []rbac.Holder, unitID string, exclude ...string) ([]string, error) {
	return route(tree, holders, unitID, exclude...)
}

// unitTree is the part of *org.Tree that route reads.
type unitTree interface {
	Unit(id string) (org.Unit, bool)
	Contains(ancestorID, id string) (bool, error)
}

// route is Route over any unitTree.
func route(tree unitTree, holders []rbac.Holder, unitID string, exclude ...string) ([]string, error) {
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
		parent, ok := tree.Unit(u.ParentID)
		if !ok {
			return nil, fmt.Errorf("route: %w: unit %q has parent %q the tree does not hold",
				org.ErrInvalidTree, u.ID, u.ParentID)
		}
		u = parent
	}
	var admins []string
	for _, h := range holders {
		if !h.OrgAdmin || !left(h) {
			continue
		}
		covers, err := tree.Contains(strings.ToLower(h.UnitID), strings.ToLower(unitID))
		if errors.Is(err, org.ErrUnknownUnit) {
			continue // an assignment at a unit the tree does not hold covers nothing
		}
		if err != nil {
			return nil, fmt.Errorf("route: assignment of %s at %s: %w", h.PersonID, h.UnitID, err)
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
// scoped to (AC-33, AC-34). As with Route, an empty result with a nil
// error means nobody can decide the trade.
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
