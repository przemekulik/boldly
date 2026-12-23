# 0017: Confirming a hold

- Status: accepted
- Date: 2026-12-23

## Context
Confirming turns a hold into a booking (ADR 0012). It touches two of the engine's modules: the booking and its
travellers belong to booking, the hold and the cabin counters belong to inventory. Each module owns its own data
(glossary), yet both sides must change together: a booking without booked cabins, or booked cabins without a
booking, must be impossible. Cancelling a booking will need the same two modules.

A booking also has at least one traveller, and guests need a short booking reference they can read out or type.

## Decision
1. **Booking leads, and asks inventory for its part inside the same transaction.** The booking module opens the
   transaction and passes it to a function of the inventory module. Inventory locks the hold, checks that it is
   this customer's, active and not expired, moves its cabins from `held` to `booked` and marks it confirmed. Booking
   then writes the booking, its audit record and its event, and commits. Neither module changes the other's
   tables. Booking may import inventory, never the reverse.
2. **An expired hold is refused even if it hasn't been released yet.** The release can come up to 30 seconds
   late; the hold's expiry time decides, not its status alone. A hold on a voyage that has since been cancelled or
   has departed is refused too: we don't sell a voyage that isn't going.
3. **The travellers' names are part of confirming,** so no booking exists without travellers. Each has a given name
   and an optional family name, as customers do. There is at least one, and no more than the booked cabins have
   room for. Who sleeps in which cabin is not recorded.
4. **The booking reference is `BLD-` and 5 random characters** from Crockford's Base32: the digits and the letters
   without `I`, `L`, `O` and `U`, which are easily misread or spell accidental words. A running number would show
   how many bookings Boldly has and what the next reference is. The database refuses a duplicate, and the engine
   draws again. A reference is not a secret: knowing one never gives access to the booking.
5. **One event, `booking.confirmed`.** There is no `hold.confirmed`: it is one change. The event leaves out the
   travellers' names, because no subscriber needs them yet.

## Consequences
- The booking, the hold and the counters can't disagree.
- Booking and inventory share a transaction, so making them separate programs would need another design. The plan
  splits the engine only if a demo needs it.
- Cancelling a booking (later in phase 2) follows rule 1.
- Whoever tracks holds by their events must also listen to `booking.confirmed`.
- A guest who needs longer than the hold lasts to enter the names must place a new hold.
- Names can't be corrected in phase 2; that needs its own call later.
- Species needs and travel documents, when they come, belong to a booking's travellers.
