# 0021: Languages

- Status: accepted
- Date: 2026-12-28

## Context
ADR 0001 keeps language support. From phase 3 the public website shows the catalog to guests, so its texts are needed in
more than one language. Two kinds of text exist: **content**, such as the description of a destination, which every
client gets through the API, and **website labels**, such as "Book now", which are part of the website's own code.

What remains is which languages we start with, what is translated, how a client asks for a language and how the texts
are stored. More languages must be possible later without redesigning anything.

## Decision
1. **We start with English and Polish.** Two is the smallest number that proves language support works. English is the
   complete language: a text without a translation is shown in English.
2. **What we sell is translated; ships and places keep one name.** Voyages, cabin classes and trek types have translated
   names, because a guest must understand them to choose. Starships and destinations are proper names. Descriptions are
   always translated. API error messages stay in English, because they are for developers.
3. **A client asks with the standard HTTP header `Accept-Language`.** The answer names the chosen language in
   `Content-Language`, and tells caches with `Vary: Accept-Language` that the same address has several answers. A
   language we don't have gives English, not an error.
4. **The header is the only way a language reaches a public HTTP API.** A language from elsewhere, such as a customer's
   profile, is turned into that header first, by the client or by a gateway.
5. **The engine chooses the language; adapters only pass the client's wish on.** The engine knows which languages exist,
   so no adapter needs its own list.
6. **All languages of a text are stored together, in one `jsonb` column:** `{"en": "…", "pl": "…"}`. The database
   insists that English is there. One column per language would need a table change for each new language. A separate
   table of translations suits teams of translators, which we don't have, and makes falling back to English harder.

## Consequences
- A new language means its content texts, one line in the engine and the website's labels. Tables, API and adapters
  don't change.
- The `name` of a voyage, cabin class or trek depends on the language, so clients must recognise things by ID.
- The database doesn't notice a misspelled language code or a missing translation. A test on the demo data checks both.
- Searching texts would need an index per language.
- A gateway that caches by address alone can give a Polish guest the English answer: a demo scenario (ADR 0016).
- Browsers always send `Accept-Language`, so a gateway can't tell a guest's choice from the browser's default. Phase 6
  (sign-in) must decide which wins when the profile says something else.
