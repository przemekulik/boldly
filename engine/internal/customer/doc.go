// Package customer implements the Customer bounded context: the accounts that make and pay for bookings. Customer
// data is personal (ADR 0007): every read of it will write an audit record. Terms follow docs/glossary.md.
package customer
