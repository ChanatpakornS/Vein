-- The sql-tester case list for migration 0013 (VEIN-034), sections A to G,
-- run by TestAC08AC58Migration0013Cases as the schema owner in one
-- transaction that ends in ROLLBACK. Each case returns one row: PASS, FAIL
-- or INFO <label>. Labels start with the case number of the list. Fixtures
-- use fixed IDs; nothing is kept.
BEGIN;
CREATE FUNCTION pg_temp.ex(label text, q text, want_state text DEFAULT NULL, want_con text DEFAULT NULL) RETURNS text
LANGUAGE plpgsql AS $$
DECLARE st text; con text; msg text;
BEGIN
  BEGIN
    EXECUTE q;
  EXCEPTION WHEN OTHERS THEN
    GET STACKED DIAGNOSTICS st = RETURNED_SQLSTATE, con = CONSTRAINT_NAME, msg = MESSAGE_TEXT;
    IF want_state IS NOT NULL AND st = ANY (string_to_array(want_state, '|')) AND (want_con IS NULL OR con = want_con) THEN
      RETURN 'PASS ' || label || ' [' || st || coalesce(' ' || nullif(con,''), '') || ']';
    END IF;
    RETURN 'FAIL ' || label || ': got ' || st || ' ' || coalesce(con,'') || ' ' || msg || '; want ' || coalesce(want_state,'ok') || ' ' || coalesce(want_con,'');
  END;
  IF want_state IS NULL THEN RETURN 'PASS ' || label || ' [ok]'; END IF;
  RETURN 'FAIL ' || label || ': succeeded; want ' || want_state || ' ' || coalesce(want_con,'');
END $$;
CREATE FUNCTION pg_temp.ck(label text, cond text) RETURNS text LANGUAGE plpgsql AS $$
DECLARE b boolean;
BEGIN
  EXECUTE 'SELECT (' || cond || ')' INTO b;
  RETURN CASE WHEN b THEN 'PASS ' ELSE 'FAIL ' END || label;
EXCEPTION WHEN OTHERS THEN
  RETURN 'FAIL ' || label || ': ' || SQLSTATE || ' ' || SQLERRM;
END $$;
CREATE FUNCTION pg_temp.rows(label text, q text, want int) RETURNS text LANGUAGE plpgsql AS $$
DECLARE n int;
BEGIN
  EXECUTE q; GET DIAGNOSTICS n = ROW_COUNT;
  RETURN CASE WHEN n = want THEN 'PASS ' ELSE 'FAIL ' END || label || ' (' || n || ' rows)';
EXCEPTION WHEN OTHERS THEN
  RETURN 'FAIL ' || label || ': ' || SQLSTATE || ' ' || SQLERRM;
END $$;
-- probe inserts a channel of org (as the current role, so under RLS when
-- scoped) with the given fields and undoes the insert, so a case leaves
-- nothing. A NULL org leaves org_id to its default.
CREATE FUNCTION pg_temp.probe(id text DEFAULT '1650000000', secret text DEFAULT '0123456789abcdef0123456789abcdef',
    token text DEFAULT 'eyJhbGciOiJIUzI1NiJ9.token', org uuid DEFAULT 'b0130000-0000-4000-8000-000000000001') RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
  BEGIN
    INSERT INTO line_channels (org_id, login_channel_id, login_channel_secret, messaging_access_token, connected_at)
    VALUES (org, id, secret, token, now());
    RAISE EXCEPTION USING ERRCODE = 'P0099', MESSAGE = 'undo';
  EXCEPTION WHEN SQLSTATE 'P0099' THEN NULL;
  END;
END $$;
-- probeo sets one orgs column of org A and undoes it.
CREATE FUNCTION pg_temp.probeo(cutoff int DEFAULT 24, lang text DEFAULT 'th') RETURNS void LANGUAGE plpgsql AS $$
BEGIN
  BEGIN
    UPDATE orgs SET trade_cutoff_hours = cutoff, default_language = lang WHERE id = 'a0130000-0000-4000-8000-000000000001';
    RAISE EXCEPTION USING ERRCODE = 'P0099', MESSAGE = 'undo';
  EXCEPTION WHEN SQLSTATE 'P0099' THEN NULL;
  END;
END $$;
GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA pg_temp TO PUBLIC;

-- fixtures (owner): orgs A and B, with no units, so only line_channels can
-- reference them; C for the foreign-key cases.
INSERT INTO orgs (id, name) VALUES ('a0130000-0000-4000-8000-000000000001','QA 0013 Org A'),('b0130000-0000-4000-8000-000000000001','QA 0013 Org B'),
 ('c0130000-0000-4000-8000-000000000001','QA 0013 Org C');

SELECT '== A defaults and NOT NULL';
SELECT pg_temp.ck('1 a new organisation has a 24 hour cutoff', $q$(SELECT trade_cutoff_hours FROM orgs WHERE id='a0130000-0000-4000-8000-000000000001') = 24$q$);
SELECT pg_temp.ck('1 a new organisation speaks th', $q$(SELECT default_language FROM orgs WHERE id='a0130000-0000-4000-8000-000000000001') = 'th'$q$);
SELECT pg_temp.ck('2 orgs.'||c||' is NOT NULL', format($q$(SELECT attnotnull FROM pg_attribute WHERE attrelid='orgs'::regclass AND attname=%L)$q$, c))
  FROM unnest(ARRAY['trade_cutoff_hours','default_language']) c;
SELECT pg_temp.ck('2 line_channels.'||c||' is NOT NULL', format($q$(SELECT attnotnull FROM pg_attribute WHERE attrelid='line_channels'::regclass AND attname=%L)$q$, c))
  FROM unnest(ARRAY['org_id','login_channel_id','login_channel_secret','messaging_access_token','connected_at']) c;
SELECT pg_temp.ck('2 line_channels has exactly those five columns', $q$(SELECT count(*) FROM pg_attribute WHERE attrelid='line_channels'::regclass AND attnum > 0 AND NOT attisdropped) = 5$q$);
SELECT pg_temp.ex('2 NULL login_channel_id', $q$SELECT pg_temp.probe(id => NULL)$q$, '23502');
SELECT pg_temp.ex('2 NULL login_channel_secret', $q$SELECT pg_temp.probe(secret => NULL)$q$, '23502');
SELECT pg_temp.ex('2 NULL messaging_access_token', $q$SELECT pg_temp.probe(token => NULL)$q$, '23502');
SELECT pg_temp.ex('2 NULL connected_at', $q$INSERT INTO line_channels (org_id, login_channel_id, login_channel_secret, messaging_access_token, connected_at) VALUES ('b0130000-0000-4000-8000-000000000001','1650000000','0123456789abcdef0123456789abcdef','eyJhbGciOiJIUzI1NiJ9.token',NULL)$q$, '23502');
SELECT pg_temp.ex('5 NULL trade_cutoff_hours', $q$UPDATE orgs SET trade_cutoff_hours = NULL WHERE id='a0130000-0000-4000-8000-000000000001'$q$, '23502');
SELECT pg_temp.ex('5 NULL default_language', $q$UPDATE orgs SET default_language = NULL WHERE id='a0130000-0000-4000-8000-000000000001'$q$, '23502');
SET LOCAL ROLE vein_app;
SELECT set_config('app.org_id','a0130000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ex('4 scoped A inserts without org_id', $q$INSERT INTO line_channels (login_channel_id, login_channel_secret, messaging_access_token, connected_at) VALUES ('1650000000','0123456789abcdef0123456789abcdef','eyJhbGciOiJIUzI1NiJ9.token-a', now())$q$);
SELECT pg_temp.ck('4 it got org A', $q$(SELECT org_id FROM line_channels) = 'a0130000-0000-4000-8000-000000000001'$q$);
RESET ROLE;
SELECT set_config('app.org_id','',true);

SELECT '== B checks';
SELECT pg_temp.ex('6 cutoff 0', $q$SELECT pg_temp.probeo(cutoff => 0)$q$, '23514', 'orgs_trade_cutoff_check');
SELECT pg_temp.ex('6 cutoff 721', $q$SELECT pg_temp.probeo(cutoff => 721)$q$, '23514', 'orgs_trade_cutoff_check');
SELECT pg_temp.ex('6 cutoff -1', $q$SELECT pg_temp.probeo(cutoff => -1)$q$, '23514', 'orgs_trade_cutoff_check');
SELECT pg_temp.ex('6 cutoff 1', $q$SELECT pg_temp.probeo(cutoff => 1)$q$);
SELECT pg_temp.ex('6 cutoff 24', $q$SELECT pg_temp.probeo(cutoff => 24)$q$);
SELECT pg_temp.ex('6 cutoff 720', $q$SELECT pg_temp.probeo(cutoff => 720)$q$);
SELECT pg_temp.ex('7 language fr', $q$SELECT pg_temp.probeo(lang => 'fr')$q$, '23514', 'orgs_default_language_check');
SELECT pg_temp.ex('7 language TH', $q$SELECT pg_temp.probeo(lang => 'TH')$q$, '23514', 'orgs_default_language_check');
SELECT pg_temp.ex('7 language empty', $q$SELECT pg_temp.probeo(lang => '')$q$, '23514', 'orgs_default_language_check');
SELECT pg_temp.ex('7 language th', $q$SELECT pg_temp.probeo(lang => 'th')$q$);
SELECT pg_temp.ex('7 language en', $q$SELECT pg_temp.probeo(lang => 'en')$q$);
SELECT pg_temp.ex('8 login id 12345', $q$SELECT pg_temp.probe(id => '12345')$q$, '23514', 'line_channels_login_id_format');
SELECT pg_temp.ex('8 login id of 21 digits', $q$SELECT pg_temp.probe(id => repeat('1', 21))$q$, '23514', 'line_channels_login_id_format');
SELECT pg_temp.ex('8 login id abc123', $q$SELECT pg_temp.probe(id => 'abc123')$q$, '23514', 'line_channels_login_id_format');
SELECT pg_temp.ex('8 login id 123456 newline', $q$SELECT pg_temp.probe(id => E'123456\n')$q$, '23514', 'line_channels_login_id_format');
SELECT pg_temp.ex('8 login id empty', $q$SELECT pg_temp.probe(id => '')$q$, '23514', 'line_channels_login_id_format');
SELECT pg_temp.ex('8 login id of 6 digits', $q$SELECT pg_temp.probe(id => '123456')$q$);
SELECT pg_temp.ex('8 login id of 20 digits', $q$SELECT pg_temp.probe(id => repeat('9', 20))$q$);
SELECT pg_temp.ex('9 secret of 31 hex', $q$SELECT pg_temp.probe(secret => repeat('a', 31))$q$, '23514', 'line_channels_login_secret_format');
SELECT pg_temp.ex('9 secret of 33 hex', $q$SELECT pg_temp.probe(secret => repeat('a', 33))$q$, '23514', 'line_channels_login_secret_format');
SELECT pg_temp.ex('9 secret uppercase', $q$SELECT pg_temp.probe(secret => '0123456789ABCDEF0123456789ABCDEF')$q$, '23514', 'line_channels_login_secret_format');
SELECT pg_temp.ex('9 secret non-hex', $q$SELECT pg_temp.probe(secret => '0123456789abcdeg0123456789abcdef')$q$, '23514', 'line_channels_login_secret_format');
SELECT pg_temp.ex('9 secret with a trailing newline', $q$SELECT pg_temp.probe(secret => E'0123456789abcdef0123456789abcdef\n')$q$, '23514', 'line_channels_login_secret_format');
SELECT pg_temp.ex('9 secret of 32 lowercase hex', $q$SELECT pg_temp.probe(secret => 'fedcba9876543210fedcba9876543210')$q$);
SELECT pg_temp.ex('10 token of 19', $q$SELECT pg_temp.probe(token => repeat('a', 19))$q$, '23514', 'line_channels_token_format');
SELECT pg_temp.ex('10 token of 1001', $q$SELECT pg_temp.probe(token => repeat('a', 1001))$q$, '23514', 'line_channels_token_format');
SELECT pg_temp.ex('10 token with a space', $q$SELECT pg_temp.probe(token => 'abcdefghij klmnopqrst')$q$, '23514', 'line_channels_token_format');
SELECT pg_temp.ex('10 token with !', $q$SELECT pg_temp.probe(token => 'abcdefghij!klmnopqrst')$q$, '23514', 'line_channels_token_format');
SELECT pg_temp.ex('10 token of 20', $q$SELECT pg_temp.probe(token => repeat('a', 20))$q$);
SELECT pg_temp.ex('10 token of 1000', $q$SELECT pg_temp.probe(token => repeat('a', 1000))$q$);
SELECT pg_temp.ex('10 token of + / = . _ -', $q$SELECT pg_temp.probe(token => 'Aa0+/=._-Aa0+/=._-Aa0')$q$);
SELECT pg_temp.ex('11 token with a trailing newline', $q$SELECT pg_temp.probe(token => E'abcdefghijklmnopqrst\n')$q$, '23514', 'line_channels_token_format');
SELECT pg_temp.ex('11 token with an inner newline', $q$SELECT pg_temp.probe(token => E'abcdefghij\nklmnopqrst')$q$, '23514', 'line_channels_token_format');

SELECT '== C keys';
SELECT pg_temp.ex('12 a second channel of A', $q$INSERT INTO line_channels (org_id, login_channel_id, login_channel_secret, messaging_access_token, connected_at) VALUES ('a0130000-0000-4000-8000-000000000001','1650000009','0123456789abcdef0123456789abcdef','eyJhbGciOiJIUzI1NiJ9.token-2', now())$q$, '23505', 'line_channels_pkey');
SELECT pg_temp.ck('12 the primary key is (org_id) alone', $q$(SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid='line_channels'::regclass AND contype='p') = 'PRIMARY KEY (org_id)'$q$);
SELECT pg_temp.ex('13 unscoped owner insert without org_id', $q$INSERT INTO line_channels (login_channel_id, login_channel_secret, messaging_access_token, connected_at) VALUES ('1650000000','0123456789abcdef0123456789abcdef','eyJhbGciOiJIUzI1NiJ9.token', now())$q$, '23502');
SELECT pg_temp.ex('13 explicit NULL org_id', $q$SELECT pg_temp.probe(org => NULL)$q$, '23502');
SELECT pg_temp.ex('14 B connects the channel ID A has', $q$INSERT INTO line_channels (org_id, login_channel_id, login_channel_secret, messaging_access_token, connected_at) VALUES ('b0130000-0000-4000-8000-000000000001','1650000000','fedcba9876543210fedcba9876543210','eyJhbGciOiJIUzI1NiJ9.token-b', now())$q$);

SELECT '== D foreign keys';
SELECT pg_temp.ex('15 channel of an unknown org', $q$SELECT pg_temp.probe(org => 'd0130000-0000-4000-8000-000000000001')$q$, '23503', 'line_channels_org_id_fkey');
INSERT INTO line_channels (org_id, login_channel_id, login_channel_secret, messaging_access_token, connected_at)
 VALUES ('c0130000-0000-4000-8000-000000000001','1650000003','0123456789abcdef0123456789abcdef','eyJhbGciOiJIUzI1NiJ9.token-c', now());
SELECT pg_temp.ex('16 delete org C, which has a channel', $q$DELETE FROM orgs WHERE id='c0130000-0000-4000-8000-000000000001'$q$, '23503', 'line_channels_org_id_fkey');
SELECT pg_temp.ex('17 delete C''s channel', $q$DELETE FROM line_channels WHERE org_id='c0130000-0000-4000-8000-000000000001'$q$);
SELECT pg_temp.ex('17 then delete org C', $q$DELETE FROM orgs WHERE id='c0130000-0000-4000-8000-000000000001'$q$);

SELECT '== E row-level security';
SET LOCAL ROLE vein_app;
SELECT set_config('app.org_id','a0130000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ck('18 A sees only its own channel', $q$(SELECT count(*) FROM line_channels) = 1 AND (SELECT org_id FROM line_channels) = 'a0130000-0000-4000-8000-000000000001'$q$);
SELECT pg_temp.ex('19 A inserts a channel of B', $q$INSERT INTO line_channels (org_id, login_channel_id, login_channel_secret, messaging_access_token, connected_at) VALUES ('b0130000-0000-4000-8000-000000000001','1650000019','0123456789abcdef0123456789abcdef','eyJhbGciOiJIUzI1NiJ9.token', now())$q$, '42501');
SELECT pg_temp.rows('20 A updates B''s channel', $q$UPDATE line_channels SET login_channel_id='1650000020' WHERE org_id='b0130000-0000-4000-8000-000000000001'$q$, 0);
SELECT pg_temp.rows('20 A deletes B''s channel', $q$DELETE FROM line_channels WHERE org_id='b0130000-0000-4000-8000-000000000001'$q$, 0);
SELECT pg_temp.ex('21 A moves its channel to B', $q$UPDATE line_channels SET org_id='b0130000-0000-4000-8000-000000000001'$q$, '42501|23505');
SELECT pg_temp.ex('21 A moves its channel to org C''s id', $q$UPDATE line_channels SET org_id='d0130000-0000-4000-8000-000000000001'$q$, '42501');
SELECT pg_temp.ex('24 a malformed secret as vein_app', $q$UPDATE line_channels SET login_channel_secret='NOT-HEX'$q$, '23514', 'line_channels_login_secret_format');
SELECT pg_temp.ex('24 a short token as vein_app', $q$UPDATE line_channels SET messaging_access_token='short'$q$, '23514', 'line_channels_token_format');
SELECT pg_temp.ex('24 a cutoff of 0 as vein_app', $q$UPDATE orgs SET trade_cutoff_hours=0 WHERE id=current_org_id()$q$, '23514', 'orgs_trade_cutoff_check');
SELECT pg_temp.ex('24 a language of fr as vein_app', $q$UPDATE orgs SET default_language='fr' WHERE id=current_org_id()$q$, '23514', 'orgs_default_language_check');
SELECT pg_temp.rows('23 A updates its own settings', $q$UPDATE orgs SET trade_cutoff_hours=12, default_language='en' WHERE id='a0130000-0000-4000-8000-000000000001'$q$, 1);
SELECT pg_temp.rows('23 A updates B''s settings', $q$UPDATE orgs SET trade_cutoff_hours=6, default_language='en' WHERE id='b0130000-0000-4000-8000-000000000001'$q$, 0);
SELECT set_config('app.org_id','',true);
SELECT pg_temp.ck('18 a cleared scope sees no channel', $q$(SELECT count(*) FROM line_channels) = 0$q$);
RESET ROLE;
SET LOCAL ROLE vein_app;
SELECT pg_temp.ck('18 an empty scope after a role reset sees no channel', $q$current_setting('app.org_id', true) = '' AND (SELECT count(*) FROM line_channels) = 0$q$);
SELECT set_config('app.org_id','b0130000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ck('18 B sees only its own channel', $q$(SELECT count(*) FROM line_channels) = 1 AND (SELECT login_channel_secret FROM line_channels) = 'fedcba9876543210fedcba9876543210'$q$);
RESET ROLE;
SELECT set_config('app.org_id','',true);
SELECT pg_temp.ck('20 B''s channel is untouched by A', $q$(SELECT login_channel_id FROM line_channels WHERE org_id='b0130000-0000-4000-8000-000000000001') = '1650000000'$q$);
SELECT pg_temp.ck('21 A''s channel is still A''s', $q$EXISTS (SELECT 1 FROM line_channels WHERE org_id='a0130000-0000-4000-8000-000000000001')$q$);
SELECT pg_temp.ck('23 A''s settings changed', $q$(SELECT (trade_cutoff_hours, default_language) FROM orgs WHERE id='a0130000-0000-4000-8000-000000000001') = (12, 'en'::text)$q$);
SELECT pg_temp.ck('23 B''s settings are untouched', $q$(SELECT (trade_cutoff_hours, default_language) FROM orgs WHERE id='b0130000-0000-4000-8000-000000000001') = (24, 'th'::text)$q$);
SELECT pg_temp.ck('22 RLS enabled with one tenant_isolation policy', $q$(SELECT relrowsecurity FROM pg_class WHERE oid='line_channels'::regclass) AND (SELECT count(*) FROM pg_policy WHERE polrelid='line_channels'::regclass) = 1 AND EXISTS (SELECT 1 FROM pg_policy WHERE polrelid='line_channels'::regclass AND polname='tenant_isolation' AND polcmd='*' AND pg_get_expr(polqual, polrelid)='(org_id = current_org_id())' AND pg_get_expr(polwithcheck, polrelid)='(org_id = current_org_id())')$q$);
SELECT pg_temp.ck('22 vein_app does not bypass RLS', $q$NOT (SELECT rolbypassrls FROM pg_roles WHERE rolname='vein_app')$q$);

SELECT '== F privileges';
SELECT pg_temp.ck('25 vein_app '||p, format('has_table_privilege(%L,%L,%L)', 'vein_app', 'line_channels', p)) FROM unnest(ARRAY['SELECT','INSERT','UPDATE','DELETE']) p;
SELECT pg_temp.ck('26 vein_app no '||p, format('NOT has_table_privilege(%L,%L,%L)', 'vein_app', 'line_channels', p)) FROM unnest(ARRAY['TRUNCATE','REFERENCES','TRIGGER']) p;
SELECT pg_temp.ck('26 vein_app is not the owner', $q$pg_get_userbyid((SELECT relowner FROM pg_class WHERE oid='line_channels'::regclass)) <> 'vein_app'$q$);
SELECT pg_temp.ck('27 vein_app UPDATE on orgs.'||c, format('has_column_privilege(%L,%L,%L,%L)', 'vein_app', 'orgs', c, 'UPDATE')) FROM unnest(ARRAY['trade_cutoff_hours','default_language']) c;
SELECT pg_temp.ck('27 vein_app SELECT on orgs.'||c, format('has_column_privilege(%L,%L,%L,%L)', 'vein_app', 'orgs', c, 'SELECT')) FROM unnest(ARRAY['trade_cutoff_hours','default_language']) c;
SET LOCAL ROLE vein_app;
SELECT set_config('app.org_id','a0130000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ex('26 vein_app truncates', $q$TRUNCATE line_channels$q$, '42501');
SELECT pg_temp.ex('26 vein_app disables row-level security', $q$ALTER TABLE line_channels DISABLE ROW LEVEL SECURITY$q$, '42501');

SELECT '== G disconnect and reconnect';
SELECT pg_temp.rows('28 A disconnects', $q$DELETE FROM line_channels$q$, 1);
SELECT pg_temp.ex('28 A reconnects', $q$INSERT INTO line_channels (login_channel_id, login_channel_secret, messaging_access_token, connected_at) VALUES ('1650000028','0123456789abcdef0123456789abcdef','eyJhbGciOiJIUzI1NiJ9.token-a2', now())$q$);
RESET ROLE;
SELECT set_config('app.org_id','',true);
SELECT pg_temp.ck('28 B''s channel survived A''s disconnect', $q$EXISTS (SELECT 1 FROM line_channels WHERE org_id='b0130000-0000-4000-8000-000000000001')$q$);
SELECT pg_temp.ck('28 A has its new channel only', $q$(SELECT login_channel_id FROM line_channels WHERE org_id='a0130000-0000-4000-8000-000000000001') = '1650000028'$q$);
SELECT pg_temp.ck('29 no foreign key references line_channels', $q$NOT EXISTS (SELECT 1 FROM pg_constraint WHERE confrelid='line_channels'::regclass)$q$);
SELECT pg_temp.ck('29 no trigger on line_channels', $q$NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgrelid='line_channels'::regclass AND NOT tgisinternal)$q$);
ROLLBACK;
