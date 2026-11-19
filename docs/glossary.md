# Boldly domain glossary

The ubiquitous language: one name per concept, used the same way in the DB, protobuf, APIs, UI and demo talk.
If code and this file disagree, one of them is wrong. Fix it.

Terms are grouped by **bounded context**. Each context becomes one module in the engine (`catalog`, `inventory`, …).
A context owns its terms; other contexts refer to them by ID only.

## Catalog: what we sell
| Term | Meaning | Not to be confused with |
|---|---|---|
| **Starship** | A vessel that carries guests. Has a name and a registry code (e.g. `BSV-1701`). In code: `starship`. | — |
| **Cabin class** | A category of quarters on a starship (Berth, Stateroom, Flag Suite), with a guest capacity per cabin and a cabin count. | Individual cabins: we don't model cabin numbers. |
| **Destination** | A place a starship can stop: a planet, moon or station. Has environment facts (gravity, atmosphere). | Port call |
| **Voyage** | One scheduled departure of a starship: dates, itinerary, status. The thing a guest books. | Itinerary (the route) |
| **Itinerary** | The ordered list of port calls of a voyage. | — |
| **Port call** | One stop of a voyage at a destination, with arrival and departure times. | Destination (the place) |
| **Trek** | A shore excursion offered at a destination during a port call, with its own capacity. Always a common noun ("Nebula Rim trek"), never paired with Star/Space. | — |

## Inventory: what is still available
| Term | Meaning |
|---|---|
| **Availability** | Cabins left per (voyage, cabin class) and places left per trek. Derived: capacity − held − booked. |
| **Hold** | A temporary claim on inventory with an expiry time (e.g. 15 min). Expired holds release their inventory automatically. |

## Booking: turning a hold into a sale
| Term | Meaning |
|---|---|
| **Booking** | A confirmed purchase: one voyage, one or more cabins, travellers, optional treks. Created by **confirming** a hold. |
| **Booking reference** | Human-friendly booking ID shown to guests (e.g. `BLD-7Q4K2`). |
| **Idempotency key** | Client-supplied key so a retried "confirm" never creates two bookings. |
| **Cancellation** | Ending a booking; releases inventory and may trigger a refund. |

## Customer: who travels
| Term | Meaning | Not to be confused with |
|---|---|---|
| **Customer** | The account that makes and pays for bookings. | Traveller |
| **Traveller** | A person on board. A booking has 1..n travellers; the customer may or may not be one of them. | Customer |
| **Species needs** | A traveller's environment requirements (gravity range, atmosphere). The AI concierge reasons with these. | — |
| **Travel document** | Fake ID/passport data attached to a traveller. Treated as PII (masking demos). | — |
| **Loyalty tier** | Customer status, named after naval ranks (Ensign → Lieutenant → Commander → Captain), that affects pricing and perks. | — |

## Pricing: what it costs
| Term | Meaning |
|---|---|
| **Fare** | The base price of a cabin class on a voyage. |
| **Quote** | A computed total for a would-be booking (fare × cabins + treks − discounts), valid until an expiry. |
| **Currency** | Credits (`CRD`, in-universe) plus EUR and USD. Amounts are stored as integer minor units. |
| **Dynamic pricing** | Fare adjustment from load factor and time to departure. |

## Partners: B2B sales
| Term | Meaning |
|---|---|
| **Partner agency** | A travel agency selling Boldly voyages through the API. |
| **Plan** | The partner's commercial tier (e.g. Free, Pro), which sets its quota. |
| **Quota** | Request or booking limits for a partner. Enforced by the gateway in demos, not the engine. |

## Operations: when things go wrong
| Term | Meaning |
|---|---|
| **Disruption** | An event that changes a voyage (e.g. "ion storm delays departure 6 h"). Drives the events and realtime demos. |
| **Scenario pack** | A named, deterministic seed data set (`baseline`, `peak-season`, `disruption`) with dates relative to today. |

## Shared: used by every context
| Term | Meaning |
|---|---|
| **Galactic Standard Date (GSD)** | Boldly's in-universe date, shown next to real timestamps, e.g. `GSD 3026.882`. Formula: (UTC year + 1000) + fraction of the year elapsed, truncated to 3 decimals. Computed only in the engine, so every API shows the same value. API fields end in `_gsd`. |
