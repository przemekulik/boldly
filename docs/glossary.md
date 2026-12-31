# Boldly domain glossary

The ubiquitous language: one name per concept, used the same way in the DB, protobuf, APIs, UI and demo talk.
If code and this file disagree, one of them is wrong. Fix it.

Terms are grouped by **bounded context**. Each context becomes one module in the engine (`catalog`, `inventory`, …).
A context owns its terms; other contexts refer to them by ID only.

**Class** says how much harm it causes if the wrong person sees the data (public, internal, personal, sensitive
personal). It decides what is audited and what never goes into logs: see [ADR 0007](adr/0007-logging-and-audit.md).

## Catalog: what we sell
| Term | Class | Meaning | Not to be confused with |
|---|---|---|---|
| **Starship** | public | A vessel that carries guests. Has a name and a registry code (e.g. `BSV-1701`). In code: `starship`. | — |
| **Cabin class** | public | A category of quarters on a starship (Berth, Stateroom, Flag Suite), with a guest capacity per cabin and a cabin count. | Individual cabins: we don't model cabin numbers. |
| **Destination** | public | A place a starship can stop at, depart from or return to: a planet, moon or station. Has environment facts (gravity, atmosphere). | Port call |
| **Voyage** | public | One scheduled departure of a starship: dates, itinerary, status. The thing a guest books. | Itinerary (the route) |
| **Departure place, return place** | public | The destinations where a voyage starts and ends, e.g. Luna Dock. Not port calls, so not in the itinerary. In code: `departs_from`, `returns_to`. | Port call |
| **Itinerary** | public | The ordered list of port calls of a voyage. | — |
| **Port call** | public | One stop of a voyage at a destination, with arrival and departure times. | Destination (the place) |
| **Trek** | public | A shore excursion offered at a destination during a port call, with its own capacity. Always a common noun ("Nebula Rim trek"). | Trek type |
| **Trek type** | public | What is the same each time a trek is offered: its name, its description, and the destination it belongs to. "Ostrani bazaar trek" is one trek type, offered as a trek on several voyages. In code: `trek_type`. | Trek (one outing a guest books) |

## Inventory: what is still available
| Term | Class | Meaning |
|---|---|---|
| **Availability** | public | Cabins left per (voyage, cabin class) and places left per trek. Derived: capacity − held − booked. |
| **Hold** | personal | A temporary claim on inventory with an expiry time (e.g. 15 min). Expired holds release their inventory automatically. |

## Booking: turning a hold into a sale
| Term | Class | Meaning |
|---|---|---|
| **Booking** | personal | A confirmed purchase: one voyage, one or more cabins, travellers, optional treks. Created by **confirming** a hold. |
| **Booking reference** | personal | Human-friendly booking ID shown to guests (e.g. `BLD-7Q4K2`). |
| **Idempotency key** | internal | Client-supplied key so a retried request never places two holds or makes two bookings. |
| **Cancellation** | personal | Ending a booking, possible until the voyage departs; releases inventory. Free of charge, because there are no payments yet. |

## Customer: who travels
| Term | Class | Meaning | Not to be confused with |
|---|---|---|---|
| **Customer** | personal | The account that makes and pays for bookings. | Traveller |
| **Traveller** | personal | A person on board. A booking has 1..n travellers; the customer may or may not be one of them. | Customer |
| **Species needs** | sensitive personal | A traveller's environment requirements (gravity range, atmosphere). The AI concierge reasons with these. | — |
| **Travel document** | sensitive personal | Fake ID/passport data attached to a traveller. Treated as PII (masking demos). | — |
| **Loyalty tier** | personal | Customer status, named after naval ranks (Ensign → Lieutenant → Commander → Captain), that affects pricing and perks. | — |

## Pricing: what it costs
| Term | Class | Meaning |
|---|---|---|
| **Fare** | public | The base price of one cabin of a class on a voyage, set in each currency. |
| **Quote** | personal | A computed total for a would-be booking (fare × cabins + treks − discounts), valid until an expiry. Not built: a hold does this job for now (ADR 0020). |
| **Currency** | public | Credits (`CRD`, in-universe) plus EUR and USD. Amounts are stored as integer minor units: hundredths, for credits too. |
| **Dynamic pricing** | internal | Fare adjustment from load factor and time to departure. Not built yet. |

## Partners: B2B sales
| Term | Class | Meaning |
|---|---|---|
| **Partner agency** | internal | A travel agency selling Boldly voyages through the API. |
| **Plan** | internal | The partner's commercial tier (e.g. Free, Pro), which sets its quota. |
| **Quota** | internal | Request or booking limits for a partner. Enforced by the gateway in demos, not the engine. |

## Operations: when things go wrong
| Term | Class | Meaning |
|---|---|---|
| **Disruption** | public | An event that changes a voyage (e.g. "ion storm delays departure 6 h"). Drives the events and realtime demos. |
| **Demo scenario** | internal | One API management problem shown in a few API calls, before and after a gateway (e.g. reading someone else's booking, then the same call refused without a login). Runs on a scenario pack. |
| **Scenario pack** | internal | A named, deterministic seed data set (`baseline`, `peak-season`, `disruption`) with dates relative to today. |

## Shared: used by every context
| Term | Class | Meaning |
|---|---|---|
| **Galactic Standard Date (GSD)** | public | Boldly's in-universe date, shown next to real timestamps, e.g. `GSD 3026.882`. Formula: (UTC year + 1000) + fraction of the year elapsed, truncated to 3 decimals. Computed only in the engine, so every API shows the same value. API fields end in `_gsd`. |
