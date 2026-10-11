-- Notifications through LINE (AC-47 to AC-49, AC-10). Each in-app notice
-- that LINE also carries waits in notifications as an outbox row until the
-- server pushes it to the person's linked LINE account; the reminder before
-- the cutoff and the daily digest are two more kinds of notice; and a
-- person who opts in to the digest has a subscription. These tables follow
-- the server README's tenancy rules.
--
-- push_state says where a notice is on its way to LINE:
--   none        in-app only: a withdrawal or a flag (AC-48, AC-54), or a
--               notice from before this migration, which is never sent;
--   pending     waiting to be pushed, from push_after on (NULL: at once);
--   sending     claimed by a push that has not reported back by
--               push_after; after that it is claimed again;
--   sent        LINE took it, at pushed_at;
--   unlinked    the person has no LINE linked, so the app alone has it
--               (AC-10);
--   no_channel  the organisation has not connected its LINE Official
--               Account (AC-08);
--   failed      LINE refused it for good, or every try failed.
-- push_tries counts the claims. payload is what a digest lists (AC-49): a
-- JSON object with the shift IDs it names and how many there were; the
-- shifts are read through row-level security when it is shown, so an ID
-- names nothing of another organisation.
--
-- The checks are added NOT VALID, so altering the table checks none of its
-- rows, and each is validated against the existing rows once the table is
-- altered. An existing notice is 'none' with no payload, so only the
-- rewritten kind check can find anything to refuse, and none of its kinds
-- were dropped. The migrator runs this file in one transaction, so the
-- lock ALTER TABLE takes is still held until it commits.
ALTER TABLE notifications
    ADD COLUMN push_state text NOT NULL DEFAULT 'none',
    ADD COLUMN push_tries integer NOT NULL DEFAULT 0,
    ADD COLUMN push_after timestamptz,
    ADD COLUMN pushed_at  timestamptz,
    ADD COLUMN payload    jsonb,
    ADD CONSTRAINT notifications_push_state_check
        CHECK (push_state IN ('none', 'pending', 'sending', 'sent', 'unlinked', 'no_channel', 'failed')) NOT VALID,
    ADD CONSTRAINT notifications_push_tries_check CHECK (push_tries BETWEEN 0 AND 10) NOT VALID,
    DROP CONSTRAINT notifications_kind_check,
    ADD CONSTRAINT notifications_kind_check CHECK (kind IN ('roster.published', 'trade.requested', 'trade.withdrawn',
        'trade.picked', 'trade.approved', 'trade.rejected', 'trade.declined', 'trade.cancelled', 'trade.expired',
        'trade.fyi', 'shift.reassigned', 'shift.flagged', 'trade.reminder', 'digest.daily')) NOT VALID,
    -- AC-48: a withdrawal is in-app only, as is a Roster Manager's flag.
    -- internal/notice queues only the kinds it lists as LINE's, so a kind
    -- added later stays in the app until it is listed there.
    ADD CONSTRAINT notifications_in_app_only
        CHECK (kind NOT IN ('trade.withdrawn', 'shift.flagged') OR push_state = 'none') NOT VALID,
    ADD CONSTRAINT notifications_pushed_check CHECK ((push_state = 'sent') = (pushed_at IS NOT NULL)) NOT VALID,
    ADD CONSTRAINT notifications_payload_check CHECK ((kind = 'digest.daily') = (payload IS NOT NULL)
        AND (payload IS NULL OR jsonb_typeof(payload) = 'object')) NOT VALID,
    ADD CONSTRAINT notifications_digest_check CHECK (kind <> 'digest.daily' OR shift_id IS NULL) NOT VALID;

ALTER TABLE notifications VALIDATE CONSTRAINT notifications_push_state_check;
ALTER TABLE notifications VALIDATE CONSTRAINT notifications_push_tries_check;
ALTER TABLE notifications VALIDATE CONSTRAINT notifications_kind_check;
ALTER TABLE notifications VALIDATE CONSTRAINT notifications_in_app_only;
ALTER TABLE notifications VALIDATE CONSTRAINT notifications_pushed_check;
ALTER TABLE notifications VALIDATE CONSTRAINT notifications_payload_check;
ALTER TABLE notifications VALIDATE CONSTRAINT notifications_digest_check;

-- The notices waiting for a push, oldest first.
CREATE INDEX notifications_to_push ON notifications (org_id, created_at, id) WHERE push_state IN ('pending', 'sending');

-- A listing whose holder or approvers were reminded that its cutoff is 12
-- hours away with their action still pending (AC-47) records when, so each
-- is reminded once.
ALTER TABLE listings ADD COLUMN reminded_at timestamptz;

-- A person who opted in to the daily digest (AC-49): at send_at, local
-- time in the organisation's time zone, 18:00 unless they change it, Vein
-- sends them one message listing the new open listings and vacancies they
-- can book. last_sent_on is the local date of the last digest, so a day
-- has one; covered_until is the instant the last digest looked up to, so
-- the next lists only listings created after it. Opting out deletes the
-- row, and so does deleting the person.
CREATE TABLE digest_subscriptions (
    org_id        uuid NOT NULL DEFAULT current_org_id() CONSTRAINT digest_subscriptions_org_id_fkey REFERENCES orgs (id),
    person_id     uuid NOT NULL,
    send_at       time NOT NULL DEFAULT '18:00' CONSTRAINT digest_subscriptions_send_at_check
                      CHECK (extract(second FROM send_at) = 0),
    opted_in_at   timestamptz NOT NULL,
    last_sent_on  date,
    covered_until timestamptz,
    CONSTRAINT digest_subscriptions_pkey PRIMARY KEY (org_id, person_id),
    CONSTRAINT digest_subscriptions_person_fk FOREIGN KEY (org_id, person_id) REFERENCES persons (org_id, id) ON DELETE CASCADE
);

ALTER TABLE digest_subscriptions ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON digest_subscriptions
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());

-- The notifier (internal/notify) works in one organisation's transaction at
-- a time, so it first needs to know which organisations have work, which
-- row-level security hides from it outside them: a notice to push, a
-- listing to remind about, or a digest due. orgs_with_notice_work returns
-- their IDs as an array, empty for none, and nothing else. It is reviewed
-- as orgs_with_due_listings (0020) is: SECURITY DEFINER, its tables named
-- with their schema, search_path pinned, executable by vein_app alone, and
-- its body pinned by the tenant guard (reviewedDefiners in
-- internal/db/db_test.go).
--
-- A digest is due at a local time, in orgs.time_zone, which is plain text.
-- The app never writes it, so every organisation keeps 0001's default,
-- Asia/Bangkok, but nothing refuses a zone written by hand, and AT TIME ZONE
-- raises on a name it does not know. So the digest branch passes over an
-- organisation whose zone is not in pg_timezone_names, rather than fail and
-- stop every organisation's pushes, reminders and digests. The test is a
-- CASE because the planner may evaluate the parts of an AND in any order.
CREATE FUNCTION orgs_with_notice_work(p_now timestamptz) RETURNS uuid[]
    LANGUAGE sql STABLE STRICT SECURITY DEFINER
    SET search_path = pg_catalog, pg_temp
    AS $$ SELECT coalesce(array_agg(DISTINCT w.org_id), '{}') FROM (SELECT n.org_id FROM public.notifications n WHERE n.push_state IN ('pending', 'sending') AND coalesce(n.push_after, '-infinity') <= p_now UNION ALL SELECT l.org_id FROM public.listings l JOIN public.shifts s ON s.org_id = l.org_id AND s.id = l.shift_id JOIN public.orgs o ON o.id = l.org_id WHERE l.state IN ('open', 'pending') AND l.reminded_at IS NULL AND s.starts_at - make_interval(hours => o.trade_cutoff_hours + 12) <= p_now AND s.starts_at - make_interval(hours => o.trade_cutoff_hours) > p_now AND (l.state = 'pending' OR EXISTS (SELECT 1 FROM public.trade_requests r WHERE r.org_id = l.org_id AND r.listing_id = l.id AND r.state = 'active')) UNION ALL SELECT d.org_id FROM public.digest_subscriptions d JOIN public.orgs o ON o.id = d.org_id WHERE CASE WHEN o.time_zone IN (SELECT z.name FROM pg_catalog.pg_timezone_names z) THEN (p_now AT TIME ZONE o.time_zone)::time >= d.send_at AND (d.last_sent_on IS NULL OR d.last_sent_on < (p_now AT TIME ZONE o.time_zone)::date) ELSE false END) w $$;
REVOKE ALL ON FUNCTION orgs_with_notice_work(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION orgs_with_notice_work(timestamptz) TO vein_app;
