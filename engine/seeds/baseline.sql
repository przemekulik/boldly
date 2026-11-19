-- Baseline scenario: a small, deterministic catalog.
-- Re-runnable: wipes the catalog tables and inserts the same rows every time.
-- IDs are fixed so demo scripts can rely on them. The first UUID block is the
-- entity type (1 starship, 2 destination, 3 voyage), the last block a counter.
-- Dates are relative to today (UTC), so voyages are always in the future.

BEGIN;

TRUNCATE port_call, voyage, destination, starship;

INSERT INTO starship (id, name, registry) VALUES
    ('00000001-0000-7000-8000-000000000001', 'Endeavour',     'BSV-1701'),
    ('00000001-0000-7000-8000-000000000002', 'Constellation', 'BSV-1017'),
    ('00000001-0000-7000-8000-000000000003', 'Intrepid',      'BSV-7465');

INSERT INTO destination (id, name, kind) VALUES
    ('00000002-0000-7000-8000-000000000001', 'Starbase Polaris', 'station'), -- departure hub
    ('00000002-0000-7000-8000-000000000002', 'Vega Prime',       'planet'),  -- Ostrani homeworld
    ('00000002-0000-7000-8000-000000000003', 'Antares IV',       'planet'),  -- Kharrak homeworld
    ('00000002-0000-7000-8000-000000000004', 'Ishara',           'moon'),    -- Seravi monasteries, moon of Antares IV
    ('00000002-0000-7000-8000-000000000005', 'Tau Ceti Outpost', 'station'); -- the frontier

-- "Today" for all demo dates: the setting boldly.today if it is given
-- (task db:seed TODAY=2026-12-01, and the tests), otherwise the real date (UTC).
-- d(n, 'hh:mm') reads as "n days from that today, at hh:mm UTC".
CREATE FUNCTION pg_temp.d(days int, at time) RETURNS timestamptz
    LANGUAGE sql AS $$
    SELECT ((coalesce(nullif(current_setting('boldly.today', true), '')::date, current_date) + days) + at)
           AT TIME ZONE 'UTC'
    $$;

INSERT INTO voyage (id, name, starship_id, departs_at, returns_at, status) VALUES
    ('00000003-0000-7000-8000-000000000001', 'Ostrani Bazaar Weekender',
     '00000001-0000-7000-8000-000000000003', pg_temp.d(3, '09:00'),  pg_temp.d(6, '18:00'),  'scheduled'),
    ('00000003-0000-7000-8000-000000000002', 'Tau Ceti Frontier Expedition',
     '00000001-0000-7000-8000-000000000001', pg_temp.d(14, '10:00'), pg_temp.d(24, '18:00'), 'scheduled'),
    ('00000003-0000-7000-8000-000000000003', 'Antares Grand Tour: Kharrak Clanlands',
     '00000001-0000-7000-8000-000000000002', pg_temp.d(30, '10:00'), pg_temp.d(44, '18:00'), 'scheduled'),
    -- Delayed by an ion storm: the first disruption, for later demos.
    ('00000003-0000-7000-8000-000000000004', 'Seravi Moonrise Pilgrimage',
     '00000001-0000-7000-8000-000000000003', pg_temp.d(45, '09:00'), pg_temp.d(50, '18:00'), 'delayed');

INSERT INTO port_call (voyage_id, seq, destination_id, arrives_at, departs_at) VALUES
    -- Ostrani Bazaar Weekender: Vega Prime
    ('00000003-0000-7000-8000-000000000001', 1, '00000002-0000-7000-8000-000000000002', pg_temp.d(4, '08:00'),  pg_temp.d(5, '18:00')),
    -- Tau Ceti Frontier Expedition: Starbase Polaris -> Tau Ceti Outpost -> Vega Prime
    ('00000003-0000-7000-8000-000000000002', 1, '00000002-0000-7000-8000-000000000001', pg_temp.d(15, '08:00'), pg_temp.d(15, '20:00')),
    ('00000003-0000-7000-8000-000000000002', 2, '00000002-0000-7000-8000-000000000005', pg_temp.d(18, '08:00'), pg_temp.d(20, '18:00')),
    ('00000003-0000-7000-8000-000000000002', 3, '00000002-0000-7000-8000-000000000002', pg_temp.d(22, '08:00'), pg_temp.d(22, '18:00')),
    -- Antares Grand Tour: Starbase Polaris -> Antares IV -> Ishara -> Vega Prime
    ('00000003-0000-7000-8000-000000000003', 1, '00000002-0000-7000-8000-000000000001', pg_temp.d(31, '08:00'), pg_temp.d(31, '18:00')),
    ('00000003-0000-7000-8000-000000000003', 2, '00000002-0000-7000-8000-000000000003', pg_temp.d(34, '08:00'), pg_temp.d(36, '18:00')),
    ('00000003-0000-7000-8000-000000000003', 3, '00000002-0000-7000-8000-000000000004', pg_temp.d(37, '08:00'), pg_temp.d(37, '20:00')),
    ('00000003-0000-7000-8000-000000000003', 4, '00000002-0000-7000-8000-000000000002', pg_temp.d(41, '08:00'), pg_temp.d(41, '18:00')),
    -- Seravi Moonrise Pilgrimage: Antares IV -> Ishara
    ('00000003-0000-7000-8000-000000000004', 1, '00000002-0000-7000-8000-000000000003', pg_temp.d(46, '08:00'), pg_temp.d(46, '18:00')),
    ('00000003-0000-7000-8000-000000000004', 2, '00000002-0000-7000-8000-000000000004', pg_temp.d(48, '08:00'), pg_temp.d(48, '20:00'));

COMMIT;

-- One-line confirmation (\t prints the value without table headers).
\t on
SELECT format('Seeded baseline: %s starships, %s destinations, %s voyages, %s port calls',
    (SELECT count(*) FROM starship), (SELECT count(*) FROM destination),
    (SELECT count(*) FROM voyage), (SELECT count(*) FROM port_call));
