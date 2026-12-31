# 0022: Catalog content

- Status: accepted (amended 2026-12-31: where a voyage starts and ends)
- Date: 2026-12-28

## Context
The catalog knows names, dates and numbers, but nothing that tells a guest why to go. The public website (phase 3) can
only show what the API returns, and the AI concierge (phase 9) can only answer from what exists. So the catalog needs
content: texts, pictures and facts about places.

One test decides what goes in: a fact is stored as its own value only if a program has a planned use for it. Everything
else belongs in the texts. How texts are translated and stored is ADR 0021.

## Decision
1. **Voyages, destinations, starships, cabin classes and trek types each have a description and a picture.** These are
   the things a guest chooses between, and the ship that carries them.
2. **A description is one plain text of two or three sentences, at most 300 characters.** A voyage page shows many of
   them together, so each can be short. Plain text works in every client; formatting would have to be turned into a page
   safely by each one.
3. **A trek type holds what is the same each time a trek is offered:** name, description and picture. It belongs to one
   destination. A trek stays what a guest books, with its own times, places and price (ADR 0019), and points to its
   trek type. In the API a trek shows these texts directly.
4. **The API returns a picture's address and a short translated text that describes it, for screen readers.** The files
   are served with the website's own files, so nothing extra has to run. The first part of the address is an engine
   setting, so the pictures can move without clients noticing.
5. **A destination has its gravity as a number (1.0 is Earth) and its atmosphere as one of a fixed list.** The website
   shows them, and the concierge will compare them with a traveller's needs.
6. **Species are part of the texts, not of the data.** Guests choose voyages, not species. One page in `docs/` says who
   the peoples are, so that the texts agree.
7. **A voyage says where it starts and where it ends, each as a destination.** These are places like any other, with a
   description and environment facts, so they need no new kind of thing. They are stored for each voyage, so one voyage
   can start or end somewhere else. They are not port calls: no trek is offered there, and the itinerary holds only the
   stops between them.

## Consequences
- The baseline data needs 26 descriptions, 26 picture texts and 17 translated names in each language, and 26 pictures.
- Treks keep their IDs, so holds, bookings and prices don't change.
- The database can't easily check that a trek's type belongs to the destination of its port call. A test on the demo
  data checks it, and the length of the descriptions.
- When the website is switched off, picture addresses lead nowhere; the rest of the API still works.
- The voyage list returns every voyage complete, so its answers grow with the descriptions. GraphQL (phase 7) lets a
  client ask for less.
- A new kind of atmosphere changes the database and the API.
- If the concierge needs species as data, phase 9 adds them. Map positions are decided together with the galaxy map.
