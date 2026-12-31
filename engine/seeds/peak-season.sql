-- Peak-season scenario: the baseline's ships and voyages after months of selling. One voyage is sold out, two are
-- nearly full, one is still easy to book, and cabins cost more.
--
-- It only adds to the baseline: task demo:reset PACK=peak-season loads baseline.sql first, in the same session, so a
-- new voyage or price there is here too, and so is its function pg_temp.d, which counts dates from today.
--
-- Every sold cabin belongs to a real booking, with the hold it came from, a customer and travellers. The file builds
-- them from short lists; nothing is random, so every reset gives the same bookings. ID blocks added to the
-- baseline's: 7 hold, 8 booking, 9 traveller; customers continue from 102.

BEGIN;

-- Builds a fixed ID: id(8, 1) is 00000008-0000-7000-8000-000000000001.
CREATE FUNCTION pg_temp.id(type int, n int) RETURNS uuid
    LANGUAGE sql AS $$
    SELECT format('%s-0000-7000-8000-%s', lpad(type::text, 8, '0'), lpad(n::text, 12, '0'))::uuid
    $$;

-- The guests: every given name with every family name of the same people. Invented, like all demo customers.
-- TEMP tables are this file's notes: Postgres drops them when the connection ends.
CREATE TEMP TABLE given AS
SELECT people, pos::int, name, count(*) OVER (PARTITION BY people)::int AS names
FROM (VALUES
    ('human',   ARRAY['Amara', 'Tomas', 'Ingrid', 'Rafael', 'Mei', 'Jonas', 'Priya', 'Samuel']),
    ('Ostrani', ARRAY['Brin', 'Tovi', 'Sella', 'Marn', 'Jessik', 'Orlo', 'Pim', 'Vetta']),
    ('Kharrak', ARRAY['Gorvek', 'Thessa', 'Urdan', 'Kragga', 'Morvath', 'Yrsha', 'Bolgar', 'Dregna']),
    ('Seravi',  ARRAY['A''Nareth', 'D''Averin', 'E''Thame', 'F''Elisar', 'G''Olune', 'H''Omira', 'I''Velle',
                      'J''Unith', 'L''Orune', 'M''Irael', 'N''Ovane', 'O''Rinath', 'P''Halune', 'R''Emiel',
                      'U''Merai', 'Z''Ephine'])
) AS p (people, list)
CROSS JOIN LATERAL unnest(p.list) WITH ORDINALITY AS u (name, pos); -- one row per name, with its position

CREATE TEMP TABLE family AS
SELECT people, name
FROM (VALUES
    ('human',   ARRAY['Okafor', 'Lindqvist', 'Moreau', 'Tanaka', 'Reyes']),
    ('Ostrani', ARRAY['Quill', 'Tarn', 'Obbe', 'Sandry', 'Veck']),
    ('Kharrak', ARRAY['of the Deep Valley', 'of the Misty Valley', 'of the River Valley', 'of the Stone Valley', 'of the Upper Valley']),
    ('Seravi',  ARRAY[NULL]) -- single names
) AS p (people, list)
CROSS JOIN LATERAL unnest(p.list) AS name;

-- Numbered from 2 (Elena's booking is 1). md5 turns each name into a fixed jumble of characters; sorting by it mixes
-- the peoples, the same way every time.
CREATE TEMP TABLE guest AS
SELECT (1 + row_number() OVER (ORDER BY md5(concat(g.name, f.name))))::int AS n,
       g.people, g.pos, g.name AS given_name, f.name AS family_name
FROM given g JOIN family f ON f.people = g.people;

-- One row per booking, of one cabin each.
CREATE TEMP TABLE sale (
    n              int PRIMARY KEY,
    reference      text NOT NULL,
    customer_id    uuid NOT NULL,
    voyage_id      uuid NOT NULL,
    cabin_class_id uuid NOT NULL,
    currency       text NOT NULL,
    travellers     int  NOT NULL,
    sold_at        timestamptz NOT NULL,
    voyage_n       int  NOT NULL -- its number among the bookings of its voyage, to share out the treks below
);

-- Elena's booking of one of the two Flag Suites to Cygnus X-1: the one a demo looks up or cancels.
INSERT INTO sale VALUES (1, 'BLD-7Q4K2', '00000005-0000-7000-8000-000000000001', '00000003-0000-7000-8000-000000000002',
    '00000004-0000-7000-8000-000000000003', 'EUR', 2, pg_temp.d(-2, '12:00'), 0);

-- Everyone else's. Two guests or more share a cabin, and the sales are spread over the last 90 days.
INSERT INTO sale
SELECT s.n, 'BLD-' || upper(left(md5('peak-season ' || s.n), 5)), pg_temp.id(5, 100 + s.n), s.voyage_id,
       s.cabin_class_id, (ARRAY['CRD', 'EUR', 'USD'])[1 + s.n % 3], 2 + s.n % (s.guests_per_cabin - 1),
       pg_temp.d(-(1 + s.n % 90), '12:00'), s.voyage_n
FROM (
    SELECT (1 + row_number() OVER (ORDER BY v.id, c.seq, copy))::int AS n, v.id AS voyage_id, c.id AS cabin_class_id,
           c.guests_per_cabin,
           (row_number() OVER (PARTITION BY v.id ORDER BY md5(concat(c.id, copy))))::int AS voyage_n
    FROM (VALUES
        ('Ostrani Bazaar Weekender',              'Berth',      20), -- sold out
        ('Ostrani Bazaar Weekender',              'Stateroom',   8), -- sold out
        ('Cygnus X-1 Expedition',                 'Berth',      27), -- 3 left
        ('Cygnus X-1 Expedition',                 'Stateroom',  15), -- 1 left; of the Flag Suites too, with Elena's
        ('Antares Grand Tour: Kharrak Clanlands', 'Berth',      36), -- 12 left
        ('Antares Grand Tour: Kharrak Clanlands', 'Stateroom',  19), -- 5 left
        ('Antares Grand Tour: Kharrak Clanlands', 'Flag Suite',  4), -- sold out
        ('Seravi Moonrise Pilgrimage',            'Berth',       4), -- 16 left
        ('Seravi Moonrise Pilgrimage',            'Stateroom',   2)  -- 6 left
    ) AS sold (voyage, class, cabins)
    JOIN voyage v ON v.name->>'en' = sold.voyage
    JOIN cabin_class c ON c.starship_id = v.starship_id AND c.name->>'en' = sold.class
    CROSS JOIN LATERAL generate_series(1, sold.cabins) AS copy -- one row per cabin sold
) AS s;

-- The trek places sold: the first so many bookings of a voyage take this many places each.
CREATE TEMP TABLE sale_trek AS
SELECT s.n, t.id AS trek_id, sold.places
FROM (VALUES
    ('Ostrani Bazaar Weekender',              'Ostrani bazaar trek',      9, 2), -- 2 of 20 left
    ('Cygnus X-1 Expedition',                 'Frontier spacewalk',       1, 1), -- 1 of 4 left, with Elena's 2
    ('Cygnus X-1 Expedition',                 'Observatory trek',         5, 2), -- 2 of 12 left
    ('Cygnus X-1 Expedition',                 'Ostrani bazaar trek',      7, 2), -- 6 of 20 left
    ('Antares Grand Tour: Kharrak Clanlands', 'Kharrak clanlands trek',   8, 2), -- sold out
    ('Antares Grand Tour: Kharrak Clanlands', 'Seravi monastery trek',    3, 2), -- 2 of 8 left
    ('Antares Grand Tour: Kharrak Clanlands', 'Ostrani bazaar trek',      6, 2), -- 8 of 20 left
    ('Seravi Moonrise Pilgrimage',            'Kharrak clanlands trek',   1, 2), -- 14 of 16 left
    ('Seravi Moonrise Pilgrimage',            'Seravi monastery trek',    1, 2)  -- 6 of 8 left
) AS sold (voyage, trek, bookings, places)
JOIN voyage v ON v.name->>'en' = sold.voyage
JOIN trek_type tt ON tt.name->>'en' = sold.trek
JOIN trek t ON t.voyage_id = v.id AND t.trek_type_id = tt.id
JOIN sale s ON s.voyage_id = v.id AND s.voyage_n BETWEEN 1 AND sold.bookings
UNION ALL
SELECT 1, '00000006-0000-7000-8000-000000000002', 2; -- Elena's spacewalk

-- From here on, the notes become rows in the real tables.

INSERT INTO customer (id, given_name, family_name, created_at)
SELECT s.customer_id, g.given_name, g.family_name, s.sold_at
FROM sale s JOIN guest g ON g.n = s.n;

INSERT INTO hold (id, customer_id, voyage_id, idempotency_key, status, currency, created_at, expires_at)
SELECT pg_temp.id(7, n), customer_id, voyage_id, 'peak-season-hold-' || n, 'confirmed', currency,
       sold_at, sold_at + interval '15 minutes'
FROM sale;

-- At the baseline's prices: these guests bought before the prices went up (the last step below).
INSERT INTO hold_cabin (hold_id, cabin_class_id, cabins, price)
SELECT pg_temp.id(7, s.n), s.cabin_class_id, 1, f.amount
FROM sale s
JOIN fare f ON f.voyage_id = s.voyage_id AND f.cabin_class_id = s.cabin_class_id AND f.currency = s.currency;

INSERT INTO hold_trek (hold_id, trek_id, places, price)
SELECT pg_temp.id(7, s.n), st.trek_id, st.places, p.amount
FROM sale s
JOIN sale_trek st ON st.n = s.n
JOIN trek_price p ON p.trek_id = st.trek_id AND p.currency = s.currency;

-- Each booking is confirmed 5 minutes after its hold, and copies the hold's lines, as the engine does (ADR 0017).
INSERT INTO booking (id, reference, customer_id, voyage_id, hold_id, idempotency_key, currency, confirmed_at)
SELECT pg_temp.id(8, n), reference, customer_id, voyage_id, pg_temp.id(7, n), 'peak-season-booking-' || n, currency,
       sold_at + interval '5 minutes'
FROM sale;

INSERT INTO booking_cabin (booking_id, cabin_class_id, cabins, price)
SELECT b.id, h.cabin_class_id, h.cabins, h.price FROM booking b JOIN hold_cabin h ON h.hold_id = b.hold_id;

INSERT INTO booking_trek (booking_id, trek_id, places, price)
SELECT b.id, h.trek_id, h.places, h.price FROM booking b JOIN hold_trek h ON h.hold_id = b.hold_id;

-- The customer travels too, with others of the same people and family name: the next given names in the list, which
-- starts again after the last one.
INSERT INTO traveller (id, booking_id, seq, given_name, family_name)
SELECT pg_temp.id(9, 10 * s.n + seq), pg_temp.id(8, s.n), seq, other.name, g.family_name
FROM sale s
JOIN guest g ON g.n = s.n
CROSS JOIN LATERAL generate_series(1, s.travellers) AS seq
JOIN given other ON other.people = g.people AND other.pos = 1 + (g.pos - 1 + seq - 1) % other.names;

INSERT INTO traveller (id, booking_id, seq, given_name, family_name) VALUES
    (pg_temp.id(9, 11), pg_temp.id(8, 1), 1, 'Elena', 'Marsh'),
    (pg_temp.id(9, 12), pg_temp.id(8, 1), 2, 'Oru',   NULL);

-- The counters are added up from the bookings, so the two always agree.
UPDATE cabin_inventory i SET booked = sold.cabins
FROM (
    SELECT b.voyage_id, bc.cabin_class_id, sum(bc.cabins)::int AS cabins
    FROM booking b JOIN booking_cabin bc ON bc.booking_id = b.id
    GROUP BY b.voyage_id, bc.cabin_class_id
) AS sold
WHERE i.voyage_id = sold.voyage_id AND i.cabin_class_id = sold.cabin_class_id;

UPDATE trek_inventory i SET booked = sold.places
FROM (SELECT trek_id, sum(places)::int AS places FROM booking_trek GROUP BY trek_id) AS sold
WHERE i.trek_id = sold.trek_id;

-- High-season prices for whoever books now: cabins cost a quarter more, rounded up to a multiple of 10 credits, euros
-- or dollars (1000 hundredths). Treks keep their prices.
UPDATE fare SET amount = ceil(amount * 1.25 / 1000) * 1000;

COMMIT;

-- One-line confirmation, like the baseline's.
\t on
SELECT format('Added peak season: %s bookings, %s travellers, %s of %s cabins left',
    (SELECT count(*) FROM booking), (SELECT count(*) FROM traveller),
    (SELECT sum(capacity - held - booked) FROM cabin_inventory), (SELECT sum(capacity) FROM cabin_inventory));
