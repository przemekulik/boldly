-- Baseline scenario: a small, deterministic catalog.
-- Loaded into empty tables by task demo:reset (ADR 0014), which rebuilds them first.
-- IDs are fixed so demo scripts can rely on them. The first UUID block is the
-- entity type (1 starship, 2 destination, 3 voyage, 4 cabin class, 5 customer, 6 trek, a trek type), the last block a
-- counter.
-- Dates are relative to today (UTC), so voyages are always in the future.

BEGIN;

-- Texts are in every language we have (ADR 0021): en English, pl Polish. A description has at most 300 characters and
-- agrees with docs/reference/peoples.md (ADR 0022).
INSERT INTO starship (id, name, registry, description) VALUES
    ('00000001-0000-7000-8000-000000000001', 'Endeavour',     'BSV-1701',
     '{"en": "Built for long distances, and for guests who like to look out of the window. Its two Flag Suites are the most sought-after rooms in our fleet.",
       "pl": "Zbudowany na dalekie trasy i dla gości, którzy lubią patrzeć przez okno. Jego dwa apartamenty flagowe to najbardziej pożądane pokoje w naszej flocie."}'),
    ('00000001-0000-7000-8000-000000000002', 'Constellation', 'BSV-1017',
     '{"en": "The largest ship in our fleet, with a concert hall and a kitchen that cooks for four worlds. Its garden fills a ring around the hull, where \"down\" is always towards the ship, so you can walk all the way round.",
       "pl": "Największy statek naszej floty, z salą koncertową i kuchnią, która gotuje dla czterech światów. Ogród wypełnia pierścień wokół kadłuba. „Dół” jest tam zawsze w stronę statku, więc możesz obejść go dookoła."}'),
    ('00000001-0000-7000-8000-000000000003', 'Intrepid',      'BSV-7465',
     '{"en": "Small, quick and friendly. Intrepid sails our short voyages, and by the second day the crew knows every guest by name.",
       "pl": "Mały, szybki i przyjazny. Intrepid lata na naszych krótkich trasach, a już drugiego dnia załoga zna każdego gościa po imieniu."}');

-- Berths are shared quarters with bunks (4 guests); staterooms and suites take 2. Constellation is the largest ship.
-- Intrepid, small and for short trips, has no Flag Suite. Endeavour has only 2 Flag Suites, so a demo can sell out
-- the last cabin quickly.
INSERT INTO cabin_class (id, starship_id, seq, name, guests_per_cabin, cabin_count, description) VALUES
    -- Endeavour
    ('00000004-0000-7000-8000-000000000001', '00000001-0000-7000-8000-000000000001', 1, '{"en": "Berth", "pl": "Koja"}', 4, 30,
     '{"en": "Four bunks, four lockers and one long window to share. The simplest way to the frontier, and the easiest way to make friends on it.",
       "pl": "Cztery koje, cztery szafki i jedno wspólne długie okno. Najprostszy sposób na podróż na rubieże i najłatwiejszy, by znaleźć tam przyjaciół."}'),
    ('00000004-0000-7000-8000-000000000002', '00000001-0000-7000-8000-000000000001', 2, '{"en": "Stateroom", "pl": "Kabina"}', 2, 16,
     '{"en": "A quiet cabin for two with a wide bed, a writing desk and a window of your own. Made for voyages long enough to finish a book.",
       "pl": "Cicha kabina dla dwojga z szerokim łóżkiem, biurkiem i własnym oknem. W sam raz na podróż, podczas której zdążysz przeczytać całą książkę."}'),
    ('00000004-0000-7000-8000-000000000003', '00000001-0000-7000-8000-000000000001', 3, '{"en": "Flag Suite", "pl": "Apartament flagowy"}', 2, 2,
     '{"en": "Two rooms at the bow for two guests, with a glass wall towards the stars ahead. There are only two of them on the ship.",
       "pl": "Dwa pokoje na dziobie dla dwojga gości, ze szklaną ścianą i widokiem na gwiazdy przed statkiem. Na pokładzie są tylko dwa takie apartamenty."}'),
    -- Constellation
    ('00000004-0000-7000-8000-000000000004', '00000001-0000-7000-8000-000000000002', 1, '{"en": "Berth", "pl": "Koja"}', 4, 48,
     '{"en": "Bunks for four on the lower deck, beside a long window that looks down into space. A glass lift takes you up to the garden. Lively in the evening and calm after lights-out.",
       "pl": "Koje dla czterech osób na dolnym pokładzie, przy długim oknie, z którego patrzysz w dół, w kosmos. Szklana winda zawiezie cię do ogrodu. Wieczorem gwarno, po zgaszeniu świateł spokojnie."}'),
    ('00000004-0000-7000-8000-000000000005', '00000001-0000-7000-8000-000000000002', 2, '{"en": "Stateroom", "pl": "Kabina"}', 2, 24,
     '{"en": "A cabin for two with a sofa, a window and a door that keeps the concert hall''s music outside, unless you leave it open.",
       "pl": "Kabina dla dwojga z sofą, oknem i drzwiami, za którymi zostaje muzyka z sali koncertowej, chyba że zostawisz je otwarte."}'),
    ('00000004-0000-7000-8000-000000000006', '00000001-0000-7000-8000-000000000002', 3, '{"en": "Flag Suite", "pl": "Apartament flagowy"}', 2, 4,
     '{"en": "The largest rooms we offer: a bedroom, a living room and a dining table for two, where the ship''s kitchen serves whatever you ask for.",
       "pl": "Największe pokoje w naszej ofercie: sypialnia, salon i stół dla dwojga, do którego kuchnia statku poda, co tylko zechcesz."}'),
    -- Intrepid
    ('00000004-0000-7000-8000-000000000007', '00000001-0000-7000-8000-000000000003', 1, '{"en": "Berth", "pl": "Koja"}', 4, 20,
     '{"en": "Four bunks in a snug cabin close to the galley. You will spend little time in it, and you will always know when breakfast is ready.",
       "pl": "Cztery koje w przytulnej kabinie blisko kuchni. Spędzisz w niej niewiele czasu i zawsze będziesz wiedzieć, kiedy śniadanie jest gotowe."}'),
    ('00000004-0000-7000-8000-000000000008', '00000001-0000-7000-8000-000000000003', 2, '{"en": "Stateroom", "pl": "Kabina"}', 2, 8,
     '{"en": "A small cabin for two with a real door, a real bed and a window. On a ship this size, that is luxury.",
       "pl": "Mała kabina dla dwojga z prawdziwymi drzwiami, prawdziwym łóżkiem i oknem. Na statku tej wielkości to luksus."}');

-- Gravity: 1 is Earth's. The descriptions say the same in words.
INSERT INTO destination (id, name, kind, gravity, atmosphere, description) VALUES
    ('00000002-0000-7000-8000-000000000001', 'Starbase Polaris', 'station', 1.0, 'oxygen', -- the first stop of longer voyages
     '{"en": "A city inside a sphere, alone in open space. Its streets and parks stand on rings at different angles, so you may look up and see someone else''s square above you. People of four worlds meet here, and ships of every size come and go all day.",
       "pl": "Miasto zamknięte w kuli, samotne w otwartej przestrzeni. Ulice i parki leżą na pierścieniach pod różnymi kątami, więc nad głową możesz zobaczyć czyjś plac. Spotykają się tu mieszkańcy czterech światów, a statki każdej wielkości przylatują i odlatują przez cały dzień."}'),
    ('00000002-0000-7000-8000-000000000002', 'Vega Prime',       'planet', 0.9, 'oxygen', -- Ostrani homeworld
     '{"en": "The bright, mild home of the Ostrani, where the bazaar is the city. Every street belongs to a family and has its own colours, on sails stretched against the white sun. Every object has a story. Never pay the first price: it would be rude.",
       "pl": "Jasny, łagodny dom Ostrani, gdzie bazar jest całym miastem. Każda ulica należy do jednej rodziny i ma własne barwy na żaglach, które chronią przed białym słońcem. Każdy przedmiot ma swoją historię. Nie płać pierwszej ceny: to nieuprzejme."}'),
    ('00000002-0000-7000-8000-000000000003', 'Antares IV',       'planet', 1.4, 'dense_oxygen', -- Kharrak homeworld
     '{"en": "The home of the Kharrak: long green valleys in the mist under a large red sun, one for each clan, with an old stone hall at its heart. The air is dense and you will feel heavier, so walk slowly. Your hosts will feed you before they ask your name.",
       "pl": "Dom Kharrak: długie zielone doliny we mgle pod wielkim czerwonym słońcem. Każda należy do jednego klanu, a jej sercem jest stary kamienny dom. Powietrze jest gęste, a ciało cięższe, więc chodź powoli. Gospodarze najpierw cię nakarmią, a dopiero potem zapytają o imię."}'),
    ('00000002-0000-7000-8000-000000000004', 'Ishara',           'moon', 0.3, 'thin_oxygen', -- Seravi monasteries, moon of Antares IV
     '{"en": "The small moon of Antares IV. Weak gravity makes every step long and slow, and the thin air carries almost no sound, so the Seravi speak with light, from tower to tower. When the green planet rises, all their monasteries light up.",
       "pl": "Mały księżyc Antares IV. Przy słabej grawitacji każdy krok jest długi i powolny, a rzadkie powietrze prawie nie niesie dźwięku, więc Seravi rozmawiają światłem, z wieży do wieży. Gdy wschodzi zielona planeta, rozświetlają się wszystkie klasztory."}'),
    ('00000002-0000-7000-8000-000000000005', 'Cygnus X-1 Station', 'station', 0.8, 'oxygen', -- the frontier
     '{"en": "A small research station at a safe distance from a black hole: a black circle in a ring of light, right outside the window. The rooms are simple, the kitchen table is long, and the crew is glad to have visitors. Sign your name on the wall before you leave.",
       "pl": "Mała stacja badawcza w bezpiecznej odległości od czarnej dziury: za oknem widać czarne koło w pierścieniu światła. Pokoje są proste, stół w kuchni długi, a załoga cieszy się z każdego gościa. Zanim odlecisz, podpisz się na ścianie."}'),
    ('00000002-0000-7000-8000-000000000006', 'Luna Dock', 'station', 0.17, 'oxygen', -- on Earth's Moon: every voyage starts and ends here
     '{"en": "Every voyage starts and ends here, on Earth''s Moon. Shuttles from Earth arrive all day. From the great window in the departure hall you see the whole Earth, and in one sixth of its gravity even your luggage feels light.",
       "pl": "Tu, na Księżycu, zaczyna się i kończy każda podróż. Promy z Ziemi przylatują przez cały dzień. Z wielkiego okna w hali odlotów widać całą Ziemię, a przy jednej szóstej jej grawitacji nawet bagaż wydaje się lekki."}');

-- "Today" for all demo dates: the setting boldly.today if it is given
-- (task demo:reset TODAY=2026-12-01, and the tests), otherwise the real date (UTC).
-- d(n, 'hh:mm') reads as "n days from that today, at hh:mm UTC".
CREATE FUNCTION pg_temp.d(days int, at time) RETURNS timestamptz
    LANGUAGE sql AS $$
    SELECT ((coalesce(nullif(current_setting('boldly.today', true), '')::date, current_date) + days) + at)
           AT TIME ZONE 'UTC'
    $$;

-- Every voyage starts and ends at Luna Dock: the last two values of each row.
INSERT INTO voyage (id, name, description, starship_id, departs_at, returns_at, status, departs_from_id, returns_to_id) VALUES
    ('00000003-0000-7000-8000-000000000001',
     '{"en": "Ostrani Bazaar Weekender", "pl": "Weekend na bazarze Ostrani"}',
     '{"en": "Three days to Vega Prime and back, made for a first trip to space. Spend a day and a half among the stalls of the great Ostrani bazaar, and come home with something you bargained for yourself.",
       "pl": "Trzy dni na Vega Prime i z powrotem, w sam raz na pierwszą podróż w kosmos. Spędź półtora dnia wśród straganów wielkiego bazaru Ostrani i wróć z czymś, co udało ci się utargować."}',
     '00000001-0000-7000-8000-000000000003', pg_temp.d(3, '09:00'),  pg_temp.d(6, '18:00'),  'scheduled',
     '00000002-0000-7000-8000-000000000006', '00000002-0000-7000-8000-000000000006'),
    ('00000003-0000-7000-8000-000000000002',
     '{"en": "Cygnus X-1 Expedition", "pl": "Wyprawa do Cygnus X-1"}',
     '{"en": "Ten days to the edge of the charted routes and back. Spend a night at a research station near a black hole, see its ring of light with your own eyes, and return by way of the great bazaar of Vega Prime.",
       "pl": "Dziesięć dni na skraj znanych szlaków i z powrotem. Spędź noc na stacji badawczej w pobliżu czarnej dziury, zobacz na własne oczy jej pierścień światła i wracaj przez wielki bazar Vega Prime."}',
     '00000001-0000-7000-8000-000000000001', pg_temp.d(14, '10:00'), pg_temp.d(24, '18:00'), 'scheduled',
     '00000002-0000-7000-8000-000000000006', '00000002-0000-7000-8000-000000000006'),
    ('00000003-0000-7000-8000-000000000003',
     '{"en": "Antares Grand Tour: Kharrak Clanlands", "pl": "Wielka podróż do Antaresa: ziemie klanów Kharrak"}',
     '{"en": "Our longest voyage: two weeks, four stops and all three peoples. Eat at a Kharrak clan''s table, walk through a silent Seravi monastery, and finish among the traders of Vega Prime.",
       "pl": "Nasza najdłuższa podróż: dwa tygodnie, cztery postoje i wszystkie trzy ludy. Zjedz przy stole klanu Kharrak, przejdź przez milczący klasztor Seravi i zakończ wyprawę wśród kupców Vega Prime."}',
     '00000001-0000-7000-8000-000000000002', pg_temp.d(30, '10:00'), pg_temp.d(44, '18:00'), 'scheduled',
     '00000002-0000-7000-8000-000000000006', '00000002-0000-7000-8000-000000000006'),
    -- Delayed by an ion storm: the first disruption, for later demos.
    ('00000003-0000-7000-8000-000000000004',
     '{"en": "Seravi Moonrise Pilgrimage", "pl": "Pielgrzymka Seravi o wschodzie księżyca"}',
     '{"en": "A quiet voyage in five days. From Antares IV, watch the moon Ishara rise and tiny lights appear on it, one by one. Then travel to the moon itself, where the Seravi speak with light.",
       "pl": "Pięć dni spokojnej podróży. Z Antares IV zobaczysz, jak wschodzi księżyc Ishara, a na nim jedno po drugim zapalają się maleńkie światła. Potem polecisz na sam księżyc, gdzie Seravi rozmawiają światłem."}',
     '00000001-0000-7000-8000-000000000003', pg_temp.d(45, '09:00'), pg_temp.d(50, '18:00'), 'delayed',
     '00000002-0000-7000-8000-000000000006', '00000002-0000-7000-8000-000000000006');

INSERT INTO port_call (voyage_id, seq, destination_id, arrives_at, departs_at) VALUES
    -- Ostrani Bazaar Weekender: Vega Prime
    ('00000003-0000-7000-8000-000000000001', 1, '00000002-0000-7000-8000-000000000002', pg_temp.d(4, '08:00'),  pg_temp.d(5, '18:00')),
    -- Cygnus X-1 Expedition: Starbase Polaris -> Cygnus X-1 Station -> Vega Prime
    ('00000003-0000-7000-8000-000000000002', 1, '00000002-0000-7000-8000-000000000001', pg_temp.d(15, '08:00'), pg_temp.d(15, '20:00')),
    ('00000003-0000-7000-8000-000000000002', 2, '00000002-0000-7000-8000-000000000005', pg_temp.d(18, '08:00'), pg_temp.d(20, '18:00')),
    ('00000003-0000-7000-8000-000000000002', 3, '00000002-0000-7000-8000-000000000002', pg_temp.d(22, '08:00'), pg_temp.d(22, '18:00')),
    -- Antares Grand Tour: Starbase Polaris -> Antares IV -> Ishara -> Vega Prime
    ('00000003-0000-7000-8000-000000000003', 1, '00000002-0000-7000-8000-000000000001', pg_temp.d(31, '08:00'), pg_temp.d(31, '18:00')),
    ('00000003-0000-7000-8000-000000000003', 2, '00000002-0000-7000-8000-000000000003', pg_temp.d(34, '08:00'), pg_temp.d(36, '18:00')),
    ('00000003-0000-7000-8000-000000000003', 3, '00000002-0000-7000-8000-000000000004', pg_temp.d(37, '08:00'), pg_temp.d(37, '20:00')),
    ('00000003-0000-7000-8000-000000000003', 4, '00000002-0000-7000-8000-000000000002', pg_temp.d(41, '08:00'), pg_temp.d(41, '18:00')),
    -- Seravi Moonrise Pilgrimage: Antares IV -> Ishara
    ('00000003-0000-7000-8000-000000000004', 1, '00000002-0000-7000-8000-000000000003', pg_temp.d(46, '08:00'), pg_temp.d(46, '23:00')), -- stays for the moonrise
    ('00000003-0000-7000-8000-000000000004', 2, '00000002-0000-7000-8000-000000000004', pg_temp.d(48, '08:00'), pg_temp.d(48, '20:00'));

-- Customers (personal data, but invented): one of each name pattern the table supports. Their peoples are only
-- hinted here; species are part of the content model (phase 3).
INSERT INTO customer (id, given_name, family_name) VALUES
    ('00000005-0000-7000-8000-000000000001', 'Elena',   'Marsh'),        -- human, from Earth
    ('00000005-0000-7000-8000-000000000002', 'Dask',    'Pell'),         -- Ostrani trader, Vega Prime
    ('00000005-0000-7000-8000-000000000003', 'Dravek',  'of the Long Valley'), -- Kharrak, Antares IV
    ('00000005-0000-7000-8000-000000000004', 'K''Lunae', NULL);          -- Seravi monastic, Ishara: a single name; '' is one ' in SQL

-- Inventory: every voyage gets one row per cabin class of its own starship, all cabins free. Made from the join,
-- not listed by hand, so a voyage can never get a cabin class of another ship (migration 00002).
INSERT INTO cabin_inventory (voyage_id, cabin_class_id, capacity)
SELECT v.id, c.id, c.cabin_count
FROM voyage v
JOIN cabin_class c ON c.starship_id = v.starship_id;

-- Trek types: what is the same each time a trek is offered, at the destination where it takes place (ADR 0022).
INSERT INTO trek_type (id, destination_id, name, description) VALUES
    ('0000000a-0000-7000-8000-000000000001', '00000002-0000-7000-8000-000000000002', -- Vega Prime
     '{"en": "Ostrani bazaar trek", "pl": "Wyprawa na bazar Ostrani"}',
     '{"en": "Walk the great bazaar with an Ostrani guide who teaches you to bargain properly. Ask for the story behind what you buy: it is part of the price.",
       "pl": "Przejdź przez wielki bazar z przewodnikiem Ostrani, który nauczy cię prawdziwej sztuki targowania. Zapytaj o historię tego, co kupujesz: jest wliczona w cenę."}'),
    ('0000000a-0000-7000-8000-000000000002', '00000002-0000-7000-8000-000000000005', -- Cygnus X-1 Station
     '{"en": "Frontier spacewalk", "pl": "Spacer kosmiczny na rubieżach"}',
     '{"en": "Leave the station in a suit and float in front of a black hole, held by a single line. All you see is the ring of light, and all you hear is your own breath. Very small groups, with a guide for every step. No experience needed.",
       "pl": "Wyjdź ze stacji w skafandrze i unoś się przed czarną dziurą, na jednej linie. Widzisz tylko pierścień światła, słyszysz tylko własny oddech. Bardzo małe grupy i przewodnik przy każdym kroku. Doświadczenie nie jest potrzebne."}'),
    ('0000000a-0000-7000-8000-000000000003', '00000002-0000-7000-8000-000000000005', -- Cygnus X-1 Station
     '{"en": "Observatory trek", "pl": "Wyprawa do obserwatorium"}',
     '{"en": "An evening at the station''s telescope with the scientists who work there. They show you how light bends around the black hole, and how much about it nobody understands yet. Bring your questions.",
       "pl": "Wieczór przy teleskopie stacji, razem z pracującymi tu naukowcami. Pokażą ci, jak światło zakrzywia się wokół czarnej dziury i jak wiele wciąż pozostaje zagadką. Przygotuj pytania."}'),
    ('0000000a-0000-7000-8000-000000000004', '00000002-0000-7000-8000-000000000003', -- Antares IV
     '{"en": "Kharrak clanlands trek", "pl": "Wyprawa na ziemie klanów Kharrak"}',
     '{"en": "A full day in the valley of a Kharrak clan: a slow walk, a very long lunch and family songs you will be asked to join. Strong gravity, so take it easy.",
       "pl": "Cały dzień w dolinie klanu Kharrak: powolny spacer, bardzo długi obiad i rodzinne pieśni, do których i ty dołączysz. Silna grawitacja, więc oszczędzaj siły."}'),
    ('0000000a-0000-7000-8000-000000000005', '00000002-0000-7000-8000-000000000004', -- Ishara
     '{"en": "Seravi monastery trek", "pl": "Wyprawa do klasztoru Seravi"}',
     '{"en": "A morning in a Seravi monastery, spent in silence. The monks show you their hand-drawn star charts without a word. When Antares IV rises, the towers light up one after another, and you light a lamp of your own.",
       "pl": "Poranek w klasztorze Seravi, spędzony w ciszy. Mnisi bez słowa pokażą ci swoje ręcznie rysowane mapy gwiazd. Gdy wschodzi Antares IV, wieże rozświetlają się jedna po drugiej, a ty zapalasz własną lampę."}');

-- Treks: each takes place while the ship is in port. Cygnus X-1 Station has two, Starbase Polaris none.
INSERT INTO trek (id, voyage_id, port_call_seq, trek_type_id, starts_at, ends_at) VALUES
    -- Ostrani Bazaar Weekender: Vega Prime
    ('00000006-0000-7000-8000-000000000001', '00000003-0000-7000-8000-000000000001', 1, '0000000a-0000-7000-8000-000000000001', pg_temp.d(4, '10:00'),  pg_temp.d(4, '14:00')), -- Ostrani bazaar
    -- Cygnus X-1 Expedition: Cygnus X-1 Station, Vega Prime
    ('00000006-0000-7000-8000-000000000002', '00000003-0000-7000-8000-000000000002', 2, '0000000a-0000-7000-8000-000000000002', pg_temp.d(19, '09:00'), pg_temp.d(19, '12:00')), -- spacewalk
    ('00000006-0000-7000-8000-000000000003', '00000003-0000-7000-8000-000000000002', 2, '0000000a-0000-7000-8000-000000000003', pg_temp.d(18, '20:00'), pg_temp.d(18, '23:00')), -- observatory
    ('00000006-0000-7000-8000-000000000004', '00000003-0000-7000-8000-000000000002', 3, '0000000a-0000-7000-8000-000000000001', pg_temp.d(22, '10:00'), pg_temp.d(22, '14:00')), -- Ostrani bazaar
    -- Antares Grand Tour: Antares IV, Ishara, Vega Prime
    ('00000006-0000-7000-8000-000000000005', '00000003-0000-7000-8000-000000000003', 2, '0000000a-0000-7000-8000-000000000004', pg_temp.d(35, '08:00'), pg_temp.d(35, '18:00')), -- Kharrak clanlands
    ('00000006-0000-7000-8000-000000000006', '00000003-0000-7000-8000-000000000003', 3, '0000000a-0000-7000-8000-000000000005', pg_temp.d(37, '09:00'), pg_temp.d(37, '13:00')), -- Seravi monastery
    ('00000006-0000-7000-8000-000000000007', '00000003-0000-7000-8000-000000000003', 4, '0000000a-0000-7000-8000-000000000001', pg_temp.d(41, '10:00'), pg_temp.d(41, '14:00')), -- Ostrani bazaar
    -- Seravi Moonrise Pilgrimage: Antares IV, Ishara
    ('00000006-0000-7000-8000-000000000008', '00000003-0000-7000-8000-000000000004', 1, '0000000a-0000-7000-8000-000000000004', pg_temp.d(46, '09:00'), pg_temp.d(46, '17:00')), -- Kharrak clanlands
    ('00000006-0000-7000-8000-000000000009', '00000003-0000-7000-8000-000000000004', 2, '0000000a-0000-7000-8000-000000000005', pg_temp.d(48, '09:00'), pg_temp.d(48, '13:00')); -- Seravi monastery

-- Places per trek, all free. The spacewalk has only 4, so a demo can sell it out quickly.
INSERT INTO trek_inventory (trek_id, capacity)
SELECT t.id, p.places
FROM trek t
JOIN trek_type tt ON tt.id = t.trek_type_id
JOIN (VALUES
    ('Ostrani bazaar trek',      20),
    ('Frontier spacewalk',        4),
    ('Observatory trek',         12),
    ('Kharrak clanlands trek',   16),
    ('Seravi monastery trek',     8)
) AS p (name, places) ON p.name = tt.name->>'en';

-- Fares per cabin, written in whole credits, euros and dollars and stored in hundredths (ADR 0020). The three are set
-- independently, not converted. The join finds each class on the voyage's own starship, so a fare can never be for a
-- class of another ship. A Berth cabin sleeps 4, so it is the cheapest way to travel.
INSERT INTO fare (voyage_id, cabin_class_id, currency, amount)
SELECT v.id, c.id, x.currency, x.whole * 100
FROM (VALUES
    ('Ostrani Bazaar Weekender',              'Berth',        800,   400,   440), -- 3 days
    ('Ostrani Bazaar Weekender',              'Stateroom',   1800,   900,   990),
    ('Cygnus X-1 Expedition',                 'Berth',       2400,  1200,  1300), -- 10 days
    ('Cygnus X-1 Expedition',                 'Stateroom',   6000,  3000,  3300),
    ('Cygnus X-1 Expedition',                 'Flag Suite', 15000,  7500,  8200),
    ('Antares Grand Tour: Kharrak Clanlands', 'Berth',       3000,  1500,  1650), -- 14 days
    ('Antares Grand Tour: Kharrak Clanlands', 'Stateroom',   8000,  4000,  4400),
    ('Antares Grand Tour: Kharrak Clanlands', 'Flag Suite', 20000, 10000, 11000),
    ('Seravi Moonrise Pilgrimage',            'Berth',       1200,   600,   660), -- 5 days
    ('Seravi Moonrise Pilgrimage',            'Stateroom',   2800,  1400,  1540)
) AS p (voyage, class, crd, eur, usd)
JOIN voyage v ON v.name->>'en' = p.voyage -- voyages and classes by their English names
JOIN cabin_class c ON c.starship_id = v.starship_id AND c.name->>'en' = p.class
-- Turns the three columns into three rows, one per currency.
CROSS JOIN LATERAL (VALUES ('CRD', p.crd), ('EUR', p.eur), ('USD', p.usd)) AS x (currency, whole);

-- Prices per place on a trek, written and stored like the fares. The same trek costs the same on every voyage.
INSERT INTO trek_price (trek_id, currency, amount)
SELECT t.id, x.currency, x.whole * 100
FROM (VALUES
    ('Ostrani bazaar trek',      120,  60,  65),
    ('Frontier spacewalk',       600, 300, 325),
    ('Observatory trek',         160,  80,  90),
    ('Kharrak clanlands trek',   300, 150, 165),
    ('Seravi monastery trek',    200, 100, 110)
) AS p (name, crd, eur, usd)
JOIN trek_type tt ON tt.name->>'en' = p.name
JOIN trek t ON t.trek_type_id = tt.id
CROSS JOIN LATERAL (VALUES ('CRD', p.crd), ('EUR', p.eur), ('USD', p.usd)) AS x (currency, whole);

COMMIT;

-- One-line confirmation (\t prints the value without table headers).
\t on
SELECT format('Seeded baseline: %s starships, %s cabin classes, %s destinations, %s voyages, %s port calls, %s inventory rows, %s customers, %s treks, %s prices',
    (SELECT count(*) FROM starship), (SELECT count(*) FROM cabin_class), (SELECT count(*) FROM destination),
    (SELECT count(*) FROM voyage), (SELECT count(*) FROM port_call), (SELECT count(*) FROM cabin_inventory),
    (SELECT count(*) FROM customer), (SELECT count(*) FROM trek),
    (SELECT count(*) FROM fare) + (SELECT count(*) FROM trek_price));
