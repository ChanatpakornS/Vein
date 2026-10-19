-- An organisation's time zone is an IANA zone (AC-66). orgs.time_zone
-- (0001) is plain text that nothing checked: a name PostgreSQL does not
-- know makes AT TIME ZONE raise, and one Go cannot load stops the server's
-- calendars, the digest and the expiry sweep for that organisation.
-- orgs_time_zone_known refuses, on every path and from every role, the
-- schema owner's included, writing a zone that is not one of
-- pg_timezone_names' names, spelled as it spells it: not an abbreviation
-- such as ICT, a POSIX rule such as UTC+7, or a name in another case. Nor
-- 'localtime', the database host's zone, or 'posixrules', zic's default
-- rules: both are zoneinfo files that some builds list, not IANA zones.
-- create-org also loads the zone as the server will (roster.Location).
--
-- It checks what is written from now on: an organisation's zone already
-- stored stays as it is, and the digest and the sweep warn about one they
-- cannot load. A BEFORE row trigger, because a CHECK constraint cannot
-- read pg_timezone_names; it reads nothing outside pg_catalog, and pins
-- search_path as the tenant guard asks of every trigger function.
CREATE FUNCTION orgs_time_zone_known() RETURNS trigger
    LANGUAGE plpgsql
    SET search_path = pg_catalog, pg_temp
    AS $$
BEGIN
    IF NEW.time_zone IN ('localtime', 'posixrules')
       OR NOT EXISTS (SELECT 1 FROM pg_catalog.pg_timezone_names z WHERE z.name = NEW.time_zone) THEN
        RAISE EXCEPTION 'time zone % is not an IANA time zone', NEW.time_zone
            USING ERRCODE = 'check_violation', CONSTRAINT = 'orgs_time_zone_check',
                  SCHEMA = TG_TABLE_SCHEMA, TABLE = TG_TABLE_NAME;
    END IF;
    RETURN NEW;
END
$$;

CREATE TRIGGER orgs_time_zone_known
    BEFORE INSERT OR UPDATE OF time_zone ON orgs
    FOR EACH ROW EXECUTE FUNCTION orgs_time_zone_known();
