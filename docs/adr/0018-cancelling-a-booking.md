# 0018: Cancelling a booking

- Status: accepted (amended 2026-12-23: fees and refunds wait for payments, not prices, ADR 0020;
  a repeat is recorded as a read)
- Date: 2026-12-23

## Context
A customer can end a booking, and its cabins go back on sale. Like confirming, this changes the booking and the
cabin counters together, so ADR 0017 rule 1 applies: booking leads and inventory does its part in the same
transaction. What remains is until when it is allowed, what a repeated request means (the answer to the first one may
have been lost), and how the REST API names an action that creates nothing.

There are no prices or payments yet, so there is nothing to charge or refund.

## Decision
1. **A booking can be cancelled until the voyage's departure time.** After that the ship has left with its guests, and
   its cabins can't be sold again. A booking on a voyage that Boldly itself cancelled can be cancelled too: the
   customer only gives something back.
2. **A cancelled booking is kept,** with the status `cancelled` and the time. It keeps its reference, cabins and
   travellers, so a guest who asks about it gets an answer. Its hold stays `confirmed`, so it can't be booked again.
3. **Cancelling again gives the same answer as the first time** and changes nothing: no second `booking.cancel`
   record or event, and no cabins given back twice. The answer shows personal data, so it is recorded as a read
   (`booking.read`, ADR 0007). This holds after departure too. So cancelling needs no idempotency key, unlike
   the actions that create something (ADR 0012 rule 3): a booking is either cancelled or it isn't.
4. **In REST it is `PUT /v1/bookings/{reference}/cancellation`,** without a body, answered with 200 and the booking.
   The address names a thing, the glossary's cancellation. HTTP defines `PUT` as safe to repeat, so clients and
   gateways may retry it by themselves, which they may not do with `POST`. `DELETE` would say that the booking is
   gone, which it isn't.
5. **The change is recorded as `booking.cancel`** in the audit records, and as the event `booking.cancelled`.

## Consequences
- A booking has a status, which every answer that shows a booking includes.
- The engine's database user may update bookings, but only the columns that cancelling changes.
- A client can't see whether its request was the one that cancelled the booking.
- Cancelling is free of charge until payments exist. A deadline, a fee or a refund would be decided then.
- Bookings on a voyage that Boldly cancels stay as they are until their customers cancel. Phase 8 (disruptions)
  decides whether that happens by itself.
