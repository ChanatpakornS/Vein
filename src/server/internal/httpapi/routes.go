package httpapi

import (
	"errors"
	"net/http"
	"slices"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/logging"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
)

// routes is the route table: every endpoint of the API, with who may call
// it. TestRoutesMatchTheContract fails unless openapi.json documents exactly
// these routes with the same access and permission.
var routes = []route{
	{method: http.MethodGet, path: "/api/v1/org", access: public, handle: getOrg},
	{method: http.MethodPost, path: "/api/v1/session", access: public, body: bodyOf[signInBody], handle: signIn, limited: true},
	{method: http.MethodPost, path: "/api/v1/session/code", access: public, body: bodyOf[signInWithCodeBody], handle: signInWithCode,
		limited: true},
	{method: http.MethodGet, path: "/api/v1/session", access: signedIn, handle: getSession},
	{method: http.MethodDelete, path: "/api/v1/session", access: signedIn, handle: signOut},
	{method: http.MethodPut, path: "/api/v1/session/password", access: signedIn, body: bodyOf[setPasswordBody], handle: setPassword},
	{method: http.MethodGet, path: "/api/v1/roles", access: permitted, perm: rbac.ManageRoles, handle: listRoles},
	{method: http.MethodPost, path: "/api/v1/roles", access: permitted, perm: rbac.ManageRoles, body: bodyOf[newRoleBody], handle: createRole},
	{method: http.MethodGet, path: "/api/v1/role-assignments", access: permitted, perm: rbac.ManageRoles, handle: listAssignments},
	{method: http.MethodPost, path: "/api/v1/role-assignments", access: permitted, perm: rbac.ManageRoles, body: bodyOf[newAssignmentBody], handle: assignRole},
	{method: http.MethodDelete, path: "/api/v1/role-assignments/{id}", access: permitted, perm: rbac.ManageRoles, handle: unassignRole},
	{method: http.MethodPost, path: "/api/v1/people/{id}/invite", access: permitted, perm: rbac.ManagePeople, handle: invitePerson},
	{method: http.MethodGet, path: "/api/v1/people", access: permitted, perm: rbac.ManagePeople, handle: listPeople},
	{method: http.MethodPost, path: "/api/v1/people/{id}/memberships", access: permitted, perm: rbac.ManagePeople, body: bodyOf[membershipBody], handle: addMembership},
	{method: http.MethodDelete, path: "/api/v1/people/{id}/memberships/{unitId}", access: permitted, perm: rbac.ManagePeople, handle: removeMembership},
	{method: http.MethodPut, path: "/api/v1/people/{id}/active", access: permitted, perm: rbac.ManagePeople, body: bodyOf[activeBody], handle: setPersonActive},
	{method: http.MethodGet, path: "/api/v1/people/{id}/data", access: permitted, perm: rbac.ManagePeople, handle: getPersonData},
	{method: http.MethodPost, path: "/api/v1/people/{id}/erase", access: permitted, perm: rbac.ManagePeople, handle: erasePerson},
	{method: http.MethodGet, path: "/api/v1/my-data", access: member, handle: getMyData},
	{method: http.MethodPost, path: "/api/v1/people/import", access: permitted, perm: rbac.ManagePeople, body: bodyOf[importBody],
		maxBody: maxImportBytes, handle: importPeople},
	{method: http.MethodGet, path: "/api/v1/settings", access: permitted, perm: rbac.ManageOrg, handle: getSettings},
	{method: http.MethodPut, path: "/api/v1/settings", access: permitted, perm: rbac.ManageOrg, body: bodyOf[settingsChangeBody], handle: updateSettings},
	{method: http.MethodPut, path: "/api/v1/settings/line", access: permitted, perm: rbac.ManageOrg, body: bodyOf[lineConnectBody], handle: connectLine},
	{method: http.MethodDelete, path: "/api/v1/settings/line", access: permitted, perm: rbac.ManageOrg, handle: disconnectLine},
	{method: http.MethodGet, path: "/api/v1/setup", access: permitted, perm: rbac.ManageOrg, handle: getSetup},
	{method: http.MethodPut, path: "/api/v1/setup/steps/{step}", access: permitted, perm: rbac.ManageOrg, body: bodyOf[stepChangeBody], handle: markSetupStep},
	{method: http.MethodGet, path: "/api/v1/rules", access: permitted, perm: rbac.ManageOrg, handle: getRules},
	{method: http.MethodPut, path: "/api/v1/rules/{trackId}/defaults", access: permitted, perm: rbac.ManageOrg,
		body: bodyOf[ruleDefaultsBody], handle: setRuleDefaults},
	{method: http.MethodPut, path: "/api/v1/rules/{trackId}/{unitId}/{rule}", access: permitted, perm: rbac.ManageOrg,
		body: bodyOf[ruleChangeBody], handle: setRule},
	{method: http.MethodDelete, path: "/api/v1/rules/{trackId}/{unitId}/{rule}", access: permitted, perm: rbac.ManageOrg,
		handle: clearRule},
	{method: http.MethodGet, path: "/api/v1/units", access: member, handle: listUnits},
	{method: http.MethodPost, path: "/api/v1/units", access: permitted, perm: rbac.ManageOrg, body: bodyOf[newUnitBody], handle: createUnit},
	{method: http.MethodPatch, path: "/api/v1/units/{id}", access: permitted, perm: rbac.ManageOrg, body: bodyOf[unitChangeBody], handle: updateUnit},
	{method: http.MethodGet, path: "/api/v1/tracks", access: member, handle: listTracks},
	{method: http.MethodPost, path: "/api/v1/tracks", access: permitted, perm: rbac.ManageOrg, body: bodyOf[newTrackBody], handle: createTrack},
	{method: http.MethodGet, path: "/api/v1/shift-types", access: member, handle: listShiftTypes},
	{method: http.MethodPost, path: "/api/v1/shift-types", access: permitted, perm: rbac.ManageOrg, body: bodyOf[shiftTypeBody], handle: createShiftType},
	{method: http.MethodPut, path: "/api/v1/shift-types/{id}", access: permitted, perm: rbac.ManageOrg, body: bodyOf[shiftTypeBody], handle: updateShiftType},
	{method: http.MethodGet, path: "/api/v1/units/{id}/rosters/{month}", access: member, handle: getRoster},
	{method: http.MethodPost, path: "/api/v1/units/{id}/rosters/{month}/shifts", access: permitted, perm: rbac.ManageRoster,
		body: bodyOf[shiftChangeBody], handle: addShift},
	{method: http.MethodPost, path: "/api/v1/units/{id}/rosters/{month}/import", access: permitted, perm: rbac.ManageRoster,
		body: bodyOf[rosterImportBody], maxBody: maxImportBytes, handle: importRoster},
	{method: http.MethodGet, path: "/api/v1/units/{id}/rosters/{month}/template", access: permitted, perm: rbac.ManageRoster,
		handle: rosterTemplate},
	{method: http.MethodGet, path: "/api/v1/units/{id}/rosters/{month}/export", access: permitted, perm: rbac.ManageRoster,
		handle: exportRoster},
	{method: http.MethodGet, path: "/api/v1/shifts/{id}", access: member, handle: getShift},
	{method: http.MethodPut, path: "/api/v1/shifts/{id}", access: permitted, perm: rbac.ManageRoster, body: bodyOf[shiftChangeBody],
		handle: changeShift},
	{method: http.MethodDelete, path: "/api/v1/shifts/{id}", access: permitted, perm: rbac.ManageRoster, handle: removeShift},
	{method: http.MethodPost, path: "/api/v1/rosters/{id}/publish", access: permitted, perm: rbac.ManageRoster,
		body: bodyOf[publishBody], handle: publishRoster},
	{method: http.MethodGet, path: "/api/v1/shifts/{id}/trade", access: member, handle: getTrade},
	{method: http.MethodPost, path: "/api/v1/shifts/{id}/release", access: member, body: bodyOf[releaseBody], handle: releaseShift},
	{method: http.MethodPost, path: "/api/v1/listings/{id}/cancel", access: member, handle: cancelListing},
	{method: http.MethodPost, path: "/api/v1/listings/{id}/requests", access: member, handle: requestListing},
	{method: http.MethodPost, path: "/api/v1/listings/{id}/pick", access: member, body: bodyOf[pickBody], handle: pickRequest},
	{method: http.MethodPost, path: "/api/v1/requests/{id}/withdraw", access: member, handle: withdrawRequest},
	{method: http.MethodGet, path: "/api/v1/approvals", access: permitted, perm: rbac.ApproveTrade, handle: listApprovals},
	{method: http.MethodGet, path: "/api/v1/listings/{id}/decision", access: permitted, perm: rbac.ApproveTrade, handle: getDecision},
	{method: http.MethodPost, path: "/api/v1/listings/{id}/approve", access: permitted, perm: rbac.ApproveTrade,
		body: bodyOf[approveBody], handle: approveListing},
	{method: http.MethodPost, path: "/api/v1/listings/{id}/reject", access: permitted, perm: rbac.ApproveTrade,
		body: bodyOf[rejectBody], handle: rejectListing},
	{method: http.MethodPost, path: "/api/v1/units/{id}/vacancies", access: permitted, perm: rbac.PostVacancy,
		body: bodyOf[vacancyBody], handle: postVacancy},
	{method: http.MethodGet, path: "/api/v1/shifts/{id}/candidates", access: permitted, perm: rbac.ReassignShift, handle: listCandidates},
	{method: http.MethodPost, path: "/api/v1/shifts/{id}/reassign", access: permitted, perm: rbac.ReassignShift,
		body: bodyOf[reassignBody], handle: reassignShift},
	{method: http.MethodGet, path: "/api/v1/my-shifts", access: member, handle: listMyShifts},
	{method: http.MethodGet, path: "/api/v1/open-shifts", access: member, handle: listOpenShifts},
	{method: http.MethodGet, path: "/api/v1/my-trades", access: member, handle: listMyTrades},
	{method: http.MethodGet, path: "/api/v1/unit-shifts", access: member, handle: listUnitShifts},
	{method: http.MethodGet, path: "/api/v1/notifications", access: member, handle: listNotices},
	{method: http.MethodPost, path: "/api/v1/notifications/read", access: member, body: bodyOf[readNoticesBody], handle: readNotices},
	{method: http.MethodGet, path: "/api/v1/digest", access: member, handle: getDigest},
	{method: http.MethodPut, path: "/api/v1/digest", access: member, body: bodyOf[setDigestBody], handle: setDigest},
	{method: http.MethodGet, path: "/api/v1/audit-events", access: permitted, perm: rbac.ViewAudit, handle: listAuditEvents},
	{method: http.MethodPost, path: "/api/v1/line/link", access: member, body: bodyOf[startLinkBody], handle: startLineLink},
	{method: http.MethodGet, path: "/api/v1/line/callback", access: member, handle: finishLineLink, failTo: lineFailed},
	{method: http.MethodDelete, path: "/api/v1/line/link", access: member, handle: unlinkLine},
}

// bodyOf returns a new *T, for a route's body field.
func bodyOf[T any]() any { return new(T) }

// orgBody is the public face of the organisation the host names, with the
// language the app starts in (AC-08) and the time zone its times are shown
// in (AC-57).
type orgBody struct {
	Name            string `json:"name"`
	Slug            string `json:"slug"`
	DefaultLanguage string `json:"defaultLanguage"`
	TimeZone        string `json:"timeZone"`
}

func getOrg(c *call) (int, any, error) {
	o, err := org.Get(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	s, err := org.GetSettings(c.ctx, c.tx)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, orgBody{Name: o.Name, Slug: o.Slug, DefaultLanguage: s.DefaultLanguage, TimeZone: o.TimeZone}, nil
}

// sessionBody is the signed-in person, as the app needs them.
type sessionBody struct {
	Person      personBody `json:"person"`
	PasswordSet bool       `json:"passwordSet"`
	// LineLinked is false until the person links LINE; the app then asks
	// them to (AC-09).
	LineLinked bool `json:"lineLinked"`
	// LineAvailable says whether LINE can be linked here: the organisation
	// has connected its own channel, or the server has one. Without it, the
	// app does not prompt a person to link LINE (AC-10).
	LineAvailable bool        `json:"lineAvailable"`
	Grants        []grantBody `json:"grants"`
	// Units are the units the person is a member of, whose rosters they see
	// (AC-14): the home unit first, when there is one, then the secondary
	// units ordered by ID, each unit once. Never null.
	Units []string `json:"units"`
}

type personBody struct {
	ID      string `json:"id"`
	StaffID string `json:"staffId"`
	Name    string `json:"name"`
}

type grantBody struct {
	UnitID      string            `json:"unitId"`
	Permissions []rbac.Permission `json:"permissions"`
}

// session returns the body for principal p.
func (c *call) session(p auth.Principal) (sessionBody, error) {
	grants, err := rbac.GrantsOf(c.ctx, c.tx, p.PersonID)
	if err != nil {
		return sessionBody{}, err
	}
	linked, err := line.Linked(c.ctx, c.tx, p.PersonID)
	if err != nil {
		return sessionBody{}, err
	}
	me, err := people.Get(c.ctx, c.tx, p.PersonID)
	if err != nil {
		return sessionBody{}, err
	}
	b := sessionBody{
		Person:        personBody{ID: p.PersonID, StaffID: p.StaffID, Name: p.Name},
		PasswordSet:   p.PasswordSet,
		LineLinked:    linked,
		LineAvailable: c.lineAvailable(),
		Grants:        make([]grantBody, 0, len(grants)),
		Units:         sessionUnits(me),
	}
	for _, g := range grants {
		b.Grants = append(b.Grants, grantBody{UnitID: g.UnitID, Permissions: g.Permissions})
	}
	return b, nil
}

// sessionUnits returns p's units for the session: the home unit first, when
// there is one, then the secondary units in their order, each unit once, in a
// slice that is never nil.
func sessionUnits(p people.Person) []string {
	ids := make([]string, 0, 1+len(p.SecondaryUnitIDs))
	for _, id := range p.UnitIDs() {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// signedInAs sets the cookie for s and returns its session body.
func (c *call) signedInAs(s auth.Session) (int, any, error) {
	p, err := auth.Lookup(c.ctx, c.tx, s.Token, c.now)
	if err != nil {
		return 0, nil, err
	}
	body, err := c.session(p)
	if err != nil {
		return 0, nil, err
	}
	c.setSession(s)
	return http.StatusOK, body, nil
}

type signInBody struct {
	StaffID  string `json:"staffId"`
	Password string `json:"password"`
}

func signIn(c *call) (int, any, error) {
	in := c.body.(*signInBody)
	s, err := auth.SignIn(c.ctx, c.tx, c.srv.Hasher, in.StaffID, in.Password, c.now)
	if err != nil {
		return c.signInFailed(err)
	}
	return c.signedInAs(s)
}

type signInWithCodeBody struct {
	StaffID string `json:"staffId"`
	Code    string `json:"code"`
}

func signInWithCode(c *call) (int, any, error) {
	in := c.body.(*signInWithCodeBody)
	s, err := auth.SignInWithCode(c.ctx, c.tx, c.srv.Hasher, in.StaffID, in.Code, c.now)
	if err != nil {
		return c.signInFailed(err)
	}
	return c.signedInAs(s)
}

// isSignInRefusal reports whether err is a sign-in refusal whose failed
// attempt the transaction must keep.
func isSignInRefusal(err error) bool {
	return errors.Is(err, auth.ErrInvalidCredentials) || errors.Is(err, auth.ErrLocked)
}

// signInFailed answers a sign-in that failed with err. A refusal is a
// failed attempt: the transaction is kept, so the person's count is
// (AC-09), and the attempt counts against the client's address (AC-68).
// The attempt that brings the address to the limit is logged, once, with
// the address and the end of its window, for the operator.
func (c *call) signInFailed(err error) (int, any, error) {
	if isSignInRefusal(err) {
		c.keepOnError = true
		if until, reached := c.srv.signInLimit.Fail(c.addr, c.now); reached {
			logging.Warn(c.ctx, "api: too many failed sign-ins from one address; refusing its sign-ins until the window ends",
				logging.Route(c.route.path), "client_addr", c.addr.String(), "until", until.UTC())
		}
	}
	return 0, nil, err
}

func getSession(c *call) (int, any, error) {
	body, err := c.session(c.principal)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, body, nil
}

func signOut(c *call) (int, any, error) {
	if err := auth.SignOut(c.ctx, c.tx, c.principal.SessionID); err != nil {
		return 0, nil, err
	}
	c.clearSession()
	return http.StatusNoContent, nil, nil
}

type setPasswordBody struct {
	// CurrentPassword is required once the person has a password.
	CurrentPassword string `json:"currentPassword"`
	Password        string `json:"password"`
}

func setPassword(c *call) (int, any, error) {
	in := c.body.(*setPasswordBody)
	err := auth.SetPassword(c.ctx, c.tx, c.srv.Hasher, c.principal, in.CurrentPassword, in.Password, c.now)
	switch {
	case errors.Is(err, auth.ErrInvalidCredentials):
		// A wrong current password counts toward the sign-in lock; commit
		// the count.
		c.keepOnError = true
		return 0, nil, errWrongPassword
	case errors.Is(err, auth.ErrLocked):
		c.keepOnError = true
		return 0, nil, err
	case errors.Is(err, auth.ErrNoSession):
		// The session ended after the dispatcher looked it up, as a sign-in
		// with a new code ends it. Nothing was changed; commit so the
		// response clears the cookie.
		c.clearSession()
		c.keepOnError = true
		return 0, nil, err
	case err != nil:
		return 0, nil, err
	}
	p := c.principal
	p.PasswordSet = true
	body, err := c.session(p)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, body, nil
}
