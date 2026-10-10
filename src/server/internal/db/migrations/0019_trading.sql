-- Trading (AC-26 to AC-40, AC-52 to AC-56): the listings of released
-- shifts and vacancies, the requests people make for them, and the
-- decisions approvers take; and in-app notices about a shift. These tables
-- follow the server README's tenancy rules.
--
-- A listing offers one shift: released by its holder (kind release,
-- AC-26) or posted unassigned by an approver (kind vacancy, AC-32). Its
-- state is open, pending once the holder picks a request (AC-29), then
-- approved, cancelled (AC-30) or expired (AC-31). A vacancy goes from open
-- straight to approved: the approver's pick is the approval. A shift has
-- at most one listing that is open or pending (listings_one_active,
-- AC-27). picked_request_id is the picked request while the listing is
-- pending and the approved one once it is approved. on_top is the whole
-- baht a holder offers on top of the shift's pay, and reason why they
-- release it (AC-26, AC-44's toggles). closed_at is set exactly when the
-- listing leaves open and pending. Deleting a shift, which a Roster
-- Manager may do (AC-17), deletes its listings, their requests and their
-- decisions with it; the audit log keeps their history.
CREATE TABLE listings (
    id                uuid NOT NULL DEFAULT gen_random_uuid(),
    org_id            uuid NOT NULL DEFAULT current_org_id() CONSTRAINT listings_org_id_fkey REFERENCES orgs (id),
    shift_id          uuid NOT NULL,
    kind              text NOT NULL CONSTRAINT listings_kind_check CHECK (kind IN ('release', 'vacancy')),
    listed_by         uuid NOT NULL,
    on_top            integer CONSTRAINT listings_on_top_check CHECK (on_top BETWEEN 1 AND 100000),
    reason            text CONSTRAINT listings_reason_check CHECK (char_length(reason) BETWEEN 1 AND 500),
    state             text NOT NULL DEFAULT 'open' CONSTRAINT listings_state_check
                          CHECK (state IN ('open', 'pending', 'approved', 'cancelled', 'expired')),
    picked_request_id uuid,
    created_at        timestamptz NOT NULL DEFAULT now(),
    closed_at         timestamptz,
    CONSTRAINT listings_pkey PRIMARY KEY (org_id, id),
    CONSTRAINT listings_shift_fk FOREIGN KEY (org_id, shift_id) REFERENCES shifts (org_id, id) ON DELETE CASCADE,
    CONSTRAINT listings_listed_by_fk FOREIGN KEY (org_id, listed_by) REFERENCES persons (org_id, id),
    CONSTRAINT listings_picked_check CHECK ((state IN ('pending', 'approved')) = (picked_request_id IS NOT NULL)),
    CONSTRAINT listings_closed_check CHECK ((state IN ('open', 'pending')) = (closed_at IS NULL)),
    CONSTRAINT listings_vacancy_check CHECK (kind = 'release' OR (on_top IS NULL AND reason IS NULL AND state <> 'pending'))
);

-- AC-27: one active listing per shift. The full index on the shift is what
-- listings_shift_fk looks up when a shift is deleted; the partial one on
-- the state is what the open shifts are browsed by (AC-20, AC-59).
CREATE UNIQUE INDEX listings_one_active ON listings (org_id, shift_id) WHERE state IN ('open', 'pending');
CREATE INDEX listings_shift ON listings (org_id, shift_id);
CREATE INDEX listings_listed_by ON listings (org_id, listed_by);
CREATE INDEX listings_active ON listings (org_id, state) WHERE state IN ('open', 'pending');

-- A request is one person asking for one listing (AC-28): active, then
-- picked by the holder (AC-29) and approved (AC-36), or withdrawn by the
-- requester, rejected by an approver (AC-39) or declined by Vein, when the
-- listing goes to someone else, closes, or the requester is no longer
-- eligible (AC-53). reason is why it was rejected or declined. A person has
-- at most one live (active or picked) request per listing
-- (trade_requests_one_live).
CREATE TABLE trade_requests (
    id           uuid NOT NULL DEFAULT gen_random_uuid(),
    org_id       uuid NOT NULL DEFAULT current_org_id() CONSTRAINT trade_requests_org_id_fkey REFERENCES orgs (id),
    listing_id   uuid NOT NULL,
    requester_id uuid NOT NULL,
    state        text NOT NULL DEFAULT 'active' CONSTRAINT trade_requests_state_check
                     CHECK (state IN ('active', 'picked', 'approved', 'withdrawn', 'rejected', 'declined')),
    reason       text CONSTRAINT trade_requests_reason_check CHECK (char_length(reason) BETWEEN 1 AND 500),
    created_at   timestamptz NOT NULL DEFAULT now(),
    closed_at    timestamptz,
    CONSTRAINT trade_requests_pkey PRIMARY KEY (org_id, id),
    -- The target of listings_picked_fk, which keeps a picked request on its
    -- own listing.
    CONSTRAINT trade_requests_id_listing_unique UNIQUE (org_id, id, listing_id),
    CONSTRAINT trade_requests_listing_fk FOREIGN KEY (org_id, listing_id) REFERENCES listings (org_id, id) ON DELETE CASCADE,
    CONSTRAINT trade_requests_requester_fk FOREIGN KEY (org_id, requester_id) REFERENCES persons (org_id, id),
    CONSTRAINT trade_requests_closed_check CHECK ((state IN ('active', 'picked')) = (closed_at IS NULL))
);

CREATE UNIQUE INDEX trade_requests_one_live ON trade_requests (org_id, listing_id, requester_id)
    WHERE state IN ('active', 'picked');
CREATE INDEX trade_requests_listing ON trade_requests (org_id, listing_id, created_at);
CREATE INDEX trade_requests_requester ON trade_requests (org_id, requester_id, state);

ALTER TABLE listings ADD CONSTRAINT listings_picked_fk FOREIGN KEY (org_id, picked_request_id, id)
    REFERENCES trade_requests (org_id, id, listing_id);

-- A decision is an approver's outcome for one request (AC-36 to AC-39), or
-- an emergency reassignment of a shift (AC-40), which has no listing and no
-- request. holder_id is who gave the shift, absent for a vacancy; taker_id
-- who took it, or whose request was rejected. results are the rule results
-- of the check the decision was taken on (AC-36), as a JSON array. An
-- override (AC-37) and a reassignment (AC-40) always have a reason.
-- Approved trades given and taken in a month count toward the trade quota
-- (AC-45).
CREATE TABLE trade_decisions (
    id         uuid NOT NULL DEFAULT gen_random_uuid(),
    org_id     uuid NOT NULL DEFAULT current_org_id() CONSTRAINT trade_decisions_org_id_fkey REFERENCES orgs (id),
    shift_id   uuid NOT NULL,
    listing_id uuid,
    request_id uuid,
    outcome    text NOT NULL CONSTRAINT trade_decisions_outcome_check CHECK (outcome IN ('approved', 'rejected', 'reassigned')),
    decided_by uuid NOT NULL,
    holder_id  uuid,
    taker_id   uuid NOT NULL,
    reason     text CONSTRAINT trade_decisions_reason_check CHECK (char_length(reason) BETWEEN 1 AND 500),
    override   boolean NOT NULL DEFAULT false,
    results    jsonb NOT NULL CONSTRAINT trade_decisions_results_check CHECK (jsonb_typeof(results) = 'array'),
    decided_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT trade_decisions_pkey PRIMARY KEY (org_id, id),
    CONSTRAINT trade_decisions_shift_fk FOREIGN KEY (org_id, shift_id) REFERENCES shifts (org_id, id) ON DELETE CASCADE,
    CONSTRAINT trade_decisions_listing_fk FOREIGN KEY (org_id, listing_id) REFERENCES listings (org_id, id) ON DELETE CASCADE,
    CONSTRAINT trade_decisions_request_fk FOREIGN KEY (org_id, request_id, listing_id)
        REFERENCES trade_requests (org_id, id, listing_id) ON DELETE CASCADE,
    CONSTRAINT trade_decisions_decided_by_fk FOREIGN KEY (org_id, decided_by) REFERENCES persons (org_id, id),
    CONSTRAINT trade_decisions_holder_fk FOREIGN KEY (org_id, holder_id) REFERENCES persons (org_id, id),
    CONSTRAINT trade_decisions_taker_fk FOREIGN KEY (org_id, taker_id) REFERENCES persons (org_id, id),
    CONSTRAINT trade_decisions_listing_check CHECK ((outcome = 'reassigned') = (listing_id IS NULL)
                                                    AND (listing_id IS NULL) = (request_id IS NULL)),
    CONSTRAINT trade_decisions_reason_required CHECK (reason IS NOT NULL OR (outcome <> 'reassigned' AND NOT override))
);

-- What the foreign keys look up, and a person's trades by time, which the
-- trade quota counts (AC-45).
CREATE INDEX trade_decisions_shift ON trade_decisions (org_id, shift_id);
CREATE INDEX trade_decisions_listing ON trade_decisions (org_id, listing_id);
CREATE INDEX trade_decisions_request ON trade_decisions (org_id, request_id, listing_id);
CREATE INDEX trade_decisions_decided_by ON trade_decisions (org_id, decided_by);
CREATE INDEX trade_decisions_holder ON trade_decisions (org_id, holder_id);
CREATE INDEX trade_decisions_taker ON trade_decisions (org_id, taker_id);

ALTER TABLE listings ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON listings
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());

ALTER TABLE trade_requests ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON trade_requests
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());

ALTER TABLE trade_decisions ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON trade_decisions
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());

-- A notice about a trade names its shift (AC-29 to AC-31, AC-35, AC-40,
-- AC-54), so the app can lead to the vein detail. Deleting the shift keeps
-- the notice and forgets the shift (ON DELETE SET NULL of shift_id alone),
-- so a listing cancelled by a Roster Manager's removal still tells everyone
-- involved (AC-17). Plan 9 sends these through LINE too, and adds the
-- reminder and the digest.
ALTER TABLE notifications
    ADD COLUMN shift_id uuid,
    DROP CONSTRAINT notifications_kind_check,
    ADD CONSTRAINT notifications_kind_check CHECK (kind IN ('roster.published', 'trade.requested', 'trade.withdrawn',
        'trade.picked', 'trade.approved', 'trade.rejected', 'trade.declined', 'trade.cancelled', 'trade.expired',
        'trade.fyi', 'shift.reassigned', 'shift.flagged')),
    ADD CONSTRAINT notifications_shift_check CHECK (kind <> 'roster.published' OR shift_id IS NULL),
    ADD CONSTRAINT notifications_shift_fk FOREIGN KEY (org_id, shift_id) REFERENCES shifts (org_id, id)
        ON DELETE SET NULL (shift_id);

CREATE INDEX notifications_shift ON notifications (org_id, shift_id);
