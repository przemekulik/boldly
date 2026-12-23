# 0020: Prices and currencies

- Status: accepted
- Date: 2026-12-23

## Context
Guests can book cabins and treks, but nothing says what they cost. Boldly sells in three currencies: credits (CRD, the
in-universe one), EUR and USD. A guest sees a price, places a hold, enters names, and confirms up to 15 minutes later.
In between, a price may change: today only a demo reset changes prices, but dynamic pricing, which raises a fare as a
ship fills up, is planned.

## Decision
1. **Boldly sets every price in all three currencies.** A cabin class on a voyage has three fares, one per currency, and
   a place on a trek has three prices. Nothing is converted, so there are no exchange rates to maintain and no rounding,
   and prices can be the round numbers a company would advertise.
2. **An amount is a whole number of the currency's smallest unit, always together with its currency.** €1,250.50 is
   125050 with EUR. Fractions such as 0.1 can't be stored exactly in the usual number types, so sums would drift.
3. **The price is fixed when the hold is placed.** The hold keeps the price of each cabin and each trek place it claims,
   and confirming copies them to the booking. A guest who confirms in time pays what the hold said, and confirming never
   fails because a price changed.
4. **The customer chooses the currency when placing the hold, and must name one.** The whole hold, and the booking made
   from it, is in that currency. A request without a currency is refused: a silent default would let a client that
   forgot it charge in the wrong currency unnoticed.

## Consequences
- The three prices are independent, so one currency can be the better deal. Changing a price means changing three
  numbers, and a new currency needs a price for everything on sale.
- Dynamic pricing must adjust all three prices, by the same percentage, and needs a rounding rule when it is built.
- If a price drops during a hold, the guest gets the lower one only with a new hold.
- Changing the currency also takes a new hold. If the old hold has the last cabin, the guest must wait until it
  expires, because a hold can't be given up early.
- The currency is part of the request, so the same idempotency key with another currency is an error (ADR 0012 rule 3).
  A retry gets the first hold with its first prices.
- A hold does the job of a quote (a total that is valid until a set time), so there are no separate quotes for now.
- Placing a hold without a currency worked before, so this breaks existing REST clients. We accept that now, because
  the API has no known users yet.
- There are still no payments. Prices say what a booking costs, but nothing is charged, so cancelling stays free
  (ADR 0018). Cancellation fees and refunds are decided when payments come.
