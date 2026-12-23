# Security policy

For anyone who finds a security problem in Boldly: how to report it.

## Report it privately
Please don't open a public issue. Instead, open the repository's **Security** tab and choose
**Report a vulnerability**. Only the maintainer sees the report. We aim to reply within 14 days.

## Good to know
- Boldly is a demo platform with invented data: there are no real customers, bookings or payments.
- It is early (2 of 12 phases in the [plan](docs/PLAN.md) are done). Some things are missing on purpose,
  e.g. logins arrive in phase 6, so until then anyone can act as any customer; those don't need a report.
- Only the newest code on `main` is supported; fixes don't go to older versions or images.
- Worth reporting: anything that would be a real hole once Boldly runs somewhere, e.g. our code
  or images leaking secrets, running code an outsider sent, or our workflows publishing what
  they shouldn't.
