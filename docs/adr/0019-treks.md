# 0019: Treks in holds and bookings

- Status: accepted
- Date: 2026-12-23

## Context
Until now a booking covers cabins only. Treks, the shore excursions guests make while the ship is in port, are the
second thing Boldly sells, and each has a limited number of places. ADR 0012 already says that a hold claims places on
treks and that they are counted like cabins. What remains is what one trek is, when a guest chooses it, how much a
booking says about it, and how many places one guest may take.

## Decision
1. **A trek belongs to one port call; a port call can have many treks, or none.** The bazaar trek on two voyages is
   two treks, each with its own ID, times and places. This way one ID says everything a client needs to name.
2. **The catalog describes a trek, inventory counts its places,** as with cabin classes. Inventory has one row per
   trek with `capacity`, `held` and `booked`, changed and checked as in ADR 0012 rule 1.
3. **Treks are chosen together with the cabins, in one hold, all or nothing.** If one trek is full, nothing is held, so
   a guest never ends up with a cabin but without the trek they came for. A hold needs at least one cabin, and all its
   treks must be on its voyage. Expiry, confirming and cancelling treat trek places like cabins.
4. **A booking records how many places it has on each trek, not who uses them,** just as it doesn't record who sleeps
   in which cabin. It keeps its own list of treks and doesn't look them up in the hold, so that a trek can be added to
   a booking later.
5. **No more places per trek than people who could go.** When holding, the limit is the number of guests the held
   cabins have room for. When confirming, it is the number of travellers named. Without a limit, a hold on one Berth
   could take every place on a trek.

## Consequences
- One request can now fail because of either kind of inventory, so the answer must say which one ran out.
- Confirming can be refused because fewer travellers are named than places held. The hold stays active: the guest
  names the others, or places a new hold with fewer places.
- Treks that take place at the same time can be in one booking: a family may split up, and we don't know who goes
  where.
- The name of a trek offered on several voyages is stored several times. When descriptions and pictures come
  (phase 3), the shared text moves to one place; the treks keep their IDs.
- A guest can't add a trek after confirming until #24 is built (phase 3).
- Who goes on which trek is not recorded until #25 is built (phase 9), so the AI concierge can't check a booked trek
  against one traveller's needs before that.
