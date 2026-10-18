package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/names"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/pdpa"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rosterexport"
	"github.com/ChanatpakornS/Vein/src/server/internal/rosterimport"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/staffimport"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// apiError is an error the API answers with a status and a stable code, which
// the app translates, with parameters for the translation.
type apiError struct {
	status int
	code   string
	params map[string]any
}

func (e *apiError) Error() string { return e.code }

// The API's own errors.
var (
	errNotFound             = &apiError{status: http.StatusNotFound, code: "not_found"}
	errNoSession            = &apiError{status: http.StatusUnauthorized, code: "no_session"}
	errPasswordRequired     = &apiError{status: http.StatusForbidden, code: "password_required"}
	errForbidden            = &apiError{status: http.StatusForbidden, code: "forbidden"}
	errBadRequest           = &apiError{status: http.StatusBadRequest, code: "bad_request"}
	errPayloadTooLarge      = &apiError{status: http.StatusRequestEntityTooLarge, code: "payload_too_large"}
	errBadOrigin            = &apiError{status: http.StatusForbidden, code: "bad_origin"}
	errUnsupportedMediaType = &apiError{status: http.StatusUnsupportedMediaType, code: "unsupported_media_type"}
	errWrongPassword        = &apiError{status: http.StatusForbidden, code: "wrong_password"}
	errPersonInactive       = &apiError{status: http.StatusConflict, code: "person_inactive"}
	errConsentRequired      = &apiError{status: http.StatusUnprocessableEntity, code: "consent_required"}
	errLINEUnavailable      = &apiError{status: http.StatusServiceUnavailable, code: "line_unavailable"}
	errInternal             = &apiError{status: http.StatusInternalServerError, code: "internal"}
	errUnavailable          = &apiError{status: http.StatusServiceUnavailable, code: "unavailable"}
)

// refusal maps an error a store returns to the API's error for it.
type refusal struct {
	is    error
	reply *apiError
}

// refusals are the package errors the API answers, in the order they are
// tried: a store error may wrap several, such as people's missing name,
// which wraps names.ErrEmpty, so the more specific ones come first. Later
// tasks add theirs.
var refusals = []refusal{
	{auth.ErrInvalidCredentials, &apiError{status: http.StatusUnauthorized, code: "invalid_credentials"}},
	{auth.ErrPasswordTooShort, &apiError{status: http.StatusUnprocessableEntity, code: "password_too_short",
		params: map[string]any{"min": auth.MinPasswordLength}}},
	{auth.ErrPasswordTooLong, &apiError{status: http.StatusUnprocessableEntity, code: "password_too_long",
		params: map[string]any{"max": auth.MaxPasswordLength}}},
	{auth.ErrPasswordInvalid, &apiError{status: http.StatusUnprocessableEntity, code: "password_invalid"}},
	{auth.ErrPasswordIsStaffID, &apiError{status: http.StatusUnprocessableEntity, code: "password_is_staff_id"}},
	{auth.ErrNoSession, errNoSession},
	{auth.ErrInactive, errPersonInactive},
	{rbac.ErrInactivePerson, errPersonInactive},
	// An escalation answers as any other missing permission.
	{rbac.ErrEscalation, errForbidden},
	{rbac.ErrUnknownPermission, &apiError{status: http.StatusUnprocessableEntity, code: "unknown_permission"}},
	{rbac.ErrNoPermissions, &apiError{status: http.StatusUnprocessableEntity, code: "no_permissions"}},
	{rbac.ErrUnknownRole, &apiError{status: http.StatusUnprocessableEntity, code: "unknown_role"}},
	{rbac.ErrDuplicateRoleName, &apiError{status: http.StatusConflict, code: "role_name_taken"}},
	{rbac.ErrAlreadyAssigned, &apiError{status: http.StatusConflict, code: "already_assigned"}},
	{rbac.ErrLastOrgAdmin, &apiError{status: http.StatusConflict, code: "last_org_admin"}},
	{org.ErrDuplicateName, &apiError{status: http.StatusConflict, code: "unit_name_taken"}},
	{org.ErrRootBoundary, &apiError{status: http.StatusConflict, code: "root_boundary"}},
	{org.ErrMoveRoot, &apiError{status: http.StatusConflict, code: "move_root"}},
	{org.ErrCycle, &apiError{status: http.StatusConflict, code: "move_cycle"}},
	{track.ErrNoRanks, &apiError{status: http.StatusUnprocessableEntity, code: "no_ranks"}},
	{track.ErrDuplicateName, &apiError{status: http.StatusConflict, code: "track_name_taken"}},
	{track.ErrDuplicateRank, &apiError{status: http.StatusUnprocessableEntity, code: "rank_name_repeated"}},
	{shifttype.ErrInvalidCode, &apiError{status: http.StatusUnprocessableEntity, code: "shift_code_invalid",
		params: map[string]any{"max": shifttype.MaxCodeLength}}},
	{shifttype.ErrInvalidStart, &apiError{status: http.StatusUnprocessableEntity, code: "shift_start_invalid"}},
	{shifttype.ErrInvalidLength, &apiError{status: http.StatusUnprocessableEntity, code: "shift_length_invalid"}},
	{shifttype.ErrInvalidColour, &apiError{status: http.StatusUnprocessableEntity, code: "colour_invalid"}},
	{shifttype.ErrDuplicateCode, &apiError{status: http.StatusConflict, code: "shift_code_taken"}},
	{shifttype.ErrTypeInUse, &apiError{status: http.StatusConflict, code: "shift_type_in_use"}},
	{staffimport.ErrUnreadable, &apiError{status: http.StatusUnprocessableEntity, code: "import_unreadable"}},
	{staffimport.ErrNoRows, &apiError{status: http.StatusUnprocessableEntity, code: "import_empty"}},
	{staffimport.ErrTooManyRows, &apiError{status: http.StatusUnprocessableEntity, code: "import_too_large",
		params: map[string]any{"max": staffimport.MaxRows}}},
	{people.ErrDuplicateStaffID, &apiError{status: http.StatusConflict, code: "staff_id_taken"}},
	{people.ErrAlreadyMember, &apiError{status: http.StatusConflict, code: "already_member"}},
	{people.ErrHomeMembership, &apiError{status: http.StatusConflict, code: "home_membership"}},
	{people.ErrRankNotInTrack, &apiError{status: http.StatusUnprocessableEntity, code: "rank_not_in_track"}},
	{roster.ErrRankNotInTrack, &apiError{status: http.StatusUnprocessableEntity, code: "rank_not_in_track"}},
	{roster.ErrStaleRoster, &apiError{status: http.StatusConflict, code: "roster_stale"}},
	{roster.ErrInvalidMonth, &apiError{status: http.StatusUnprocessableEntity, code: "month_invalid"}},
	{roster.ErrInvalidDate, &apiError{status: http.StatusUnprocessableEntity, code: "date_invalid"}},
	{roster.ErrInvalidRange, &apiError{status: http.StatusUnprocessableEntity, code: "range_invalid",
		params: map[string]any{"maxDays": roster.MaxRangeDays}}},
	{roster.ErrInactiveHolder, &apiError{status: http.StatusConflict, code: "holder_inactive"}},
	{roster.ErrNotMember, &apiError{status: http.StatusUnprocessableEntity, code: "not_member"}},
	{roster.ErrWrongTrack, &apiError{status: http.StatusUnprocessableEntity, code: "shift_type_wrong_track"}},
	{roster.ErrTypeNotAtUnit, &apiError{status: http.StatusUnprocessableEntity, code: "shift_type_not_here"}},
	{roster.ErrOverlap, &apiError{status: http.StatusConflict, code: "shift_overlap"}},
	{roster.ErrTraded, &apiError{status: http.StatusConflict, code: "shift_traded"}},
	{roster.ErrNoRoster, errNotFound},
	{org.ErrInvalidCutoff, &apiError{status: http.StatusUnprocessableEntity, code: "cutoff_invalid",
		params: map[string]any{"max": org.MaxTradeCutoffHours}}},
	{org.ErrInvalidLanguage, &apiError{status: http.StatusUnprocessableEntity, code: "language_invalid"}},
	{rules.ErrUnknownRule, errNotFound},
	{rules.ErrInvalidSeverity, &apiError{status: http.StatusUnprocessableEntity, code: "rule_severity_invalid"}},
	{rules.ErrInvalidLimit, &apiError{status: http.StatusUnprocessableEntity, code: "rule_limit_invalid"}},
	{rules.ErrInvalidQuota, &apiError{status: http.StatusUnprocessableEntity, code: "rule_quota_invalid",
		params: map[string]any{"entries": rules.MaxQuotas, "codes": rules.MaxQuotaCodes, "days": rules.MaxQuotaDays}}},
	{rules.ErrInvalidProfile, &apiError{status: http.StatusUnprocessableEntity, code: "rule_defaults_invalid"}},
	{rules.ErrLockedAbove, &apiError{status: http.StatusConflict, code: "rule_locked"}},
	{audit.ErrInvalidQuery, errBadRequest},
	{notice.ErrInvalidDigestTime, &apiError{status: http.StatusUnprocessableEntity, code: "digest_time_invalid"}},
	{trade.ErrNotHolder, &apiError{status: http.StatusForbidden, code: "not_holder"}},
	{trade.ErrNotRequester, &apiError{status: http.StatusForbidden, code: "not_requester"}},
	{trade.ErrInactive, errPersonInactive},
	{trade.ErrCutoffPassed, &apiError{status: http.StatusConflict, code: "cutoff_passed"}},
	{trade.ErrAlreadyListed, &apiError{status: http.StatusConflict, code: "already_listed"}},
	{trade.ErrOnTopOff, &apiError{status: http.StatusUnprocessableEntity, code: "on_top_off"}},
	{trade.ErrInvalidOnTop, &apiError{status: http.StatusUnprocessableEntity, code: "on_top_invalid",
		params: map[string]any{"max": trade.MaxOnTop}}},
	{trade.ErrReasonRequired, &apiError{status: http.StatusUnprocessableEntity, code: "reason_required"}},
	{trade.ErrInvalidReason, &apiError{status: http.StatusUnprocessableEntity, code: "reason_invalid",
		params: map[string]any{"max": trade.MaxReason}}},
	{trade.ErrOwnShift, &apiError{status: http.StatusConflict, code: "own_shift"}},
	{rules.ErrOwnShift, &apiError{status: http.StatusConflict, code: "own_shift"}},
	{trade.ErrAlreadyRequested, &apiError{status: http.StatusConflict, code: "already_requested"}},
	{trade.ErrRejectedBefore, &apiError{status: http.StatusConflict, code: "rejected_before"}},
	{trade.ErrBlocked, &apiError{status: http.StatusConflict, code: "trade_blocked"}},
	{trade.ErrNotEligible, &apiError{status: http.StatusConflict, code: "not_eligible"}},
	{trade.ErrNoApprover, &apiError{status: http.StatusConflict, code: "no_approver"}},
	{trade.ErrAlreadyDecided, &apiError{status: http.StatusConflict, code: "already_decided"}},
	{trade.ErrWrongKind, &apiError{status: http.StatusConflict, code: "wrong_kind"}},
	{trade.ErrConflict, &apiError{status: http.StatusForbidden, code: "approver_conflict"}},
	{trade.ErrExpired, &apiError{status: http.StatusConflict, code: "expired"}},
	{trade.ErrOverrideRequired, &apiError{status: http.StatusConflict, code: "override_required"}},
	{trade.ErrOverrideNotAllowed, &apiError{status: http.StatusForbidden, code: "override_not_allowed"}},
	{trade.ErrNotPublished, &apiError{status: http.StatusConflict, code: "roster_not_published"}},
	{rosterexport.ErrNotPublished, &apiError{status: http.StatusConflict, code: "roster_not_published"}},
	{pdpa.ErrStillActive, &apiError{status: http.StatusConflict, code: "person_active"}},
	{people.ErrErased, &apiError{status: http.StatusConflict, code: "person_erased"}},
	{trade.ErrTypeElsewhere, &apiError{status: http.StatusUnprocessableEntity, code: "shift_type_not_here"}},
	{trade.ErrNotUrgent, &apiError{status: http.StatusConflict, code: "not_urgent"}},
	{trade.ErrStarted, &apiError{status: http.StatusConflict, code: "shift_started"}},
	{line.ErrInvalidChannel, &apiError{status: http.StatusUnprocessableEntity, code: "line_channel_invalid"}},
	{names.ErrEmpty, &apiError{status: http.StatusUnprocessableEntity, code: "name_required"}},
	{names.ErrInvalid, &apiError{status: http.StatusUnprocessableEntity, code: "name_invalid"}},
	{db.ErrNotFound, errNotFound},
}

// toAPIError returns the API's error for err, and whether the API knows it.
// An error it does not know becomes errInternal.
func toAPIError(err error) (*apiError, bool) {
	var ae *apiError
	if errors.As(err, &ae) {
		return ae, true
	}
	var header *rosterimport.HeaderError
	if errors.As(err, &header) {
		return &apiError{status: http.StatusUnprocessableEntity, code: "roster_header_invalid",
			params: map[string]any{"column": header.Column, "want": header.Want}}, true
	}
	var locked *auth.LockedError
	if errors.As(err, &locked) {
		return &apiError{status: http.StatusTooManyRequests, code: "locked",
			params: map[string]any{"until": locked.Until.UTC().Format(time.RFC3339)}}, true
	}
	for _, r := range refusals {
		if errors.Is(err, r.is) {
			return r.reply, true
		}
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return errUnavailable, true
	}
	return errInternal, false
}

// errorBody is the JSON body of every error response.
type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code   string         `json:"code"`
	Params map[string]any `json:"params,omitempty"`
}

// writeError writes ae as the response.
func writeError(w http.ResponseWriter, ae *apiError) {
	writeJSON(w, ae.status, errorBody{Error: errorDetail{Code: ae.code, Params: ae.params}})
}
