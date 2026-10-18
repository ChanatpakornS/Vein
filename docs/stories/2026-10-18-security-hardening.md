# Vein Security Hardening — Address Lockout, LINE Login Checks, Host-Only Cookie and Quiet Errors

## Overview

M1 deferred four small security items to before real users arrive. Sign-in
lockout counts failures per person only, so trying one password across
many staff IDs is never slowed. The LINE Login callback skips the nonce,
issuer and expiry checks. The session cookie lacks the `__Host-` prefix.
An unexpected `migrate` argument is echoed back and could print a pasted
database password. This story closes all four without changing how staff
sign in day to day.

## What objective of the user story

- As the **hospital**, I want password guessing across many staff IDs
  slowed down, so that a weak password is not found by spraying.
- As a **staff member**, I want my LINE account linked only by a LINE
  answer meant for my own request, so that nobody can link theirs to me.
- As the **hospital**, I want the session cookie bound to Vein's exact host,
  so that no sibling subdomain can set or read it.
- As an **operator**, I want command errors never to print secrets, so
  that a log or a screen share does not leak a database password.

## Acceptance Criteria

- **AC-68 Lockout per address.** Given failed sign-ins from one network
  address across any staff IDs, when they pass a limit within a window,
  then further sign-in attempts from that address are refused until the
  window ends, with the same answer whether or not the staff ID exists.
  The limit and window come from the server configuration, with defaults
  high enough that a ward sharing one address is not locked out by normal
  mistakes. A person's own lockout keeps working as today.
- **AC-69 LINE Login checks.** Given the LINE Login callback, when LINE's
  ID token has a nonce other than the one Vein issued for that link
  request, an issuer other than `https://access.line.me`, an audience other
  than the organisation's LOGIN channel, or has expired, then the link is
  refused, nothing is linked, and the link request cannot be retried with
  another answer.
- **AC-70 Host-only session cookie.** Given a sign-in over HTTPS, when Vein
  sets the session cookie, then it is named `__Host-vein_session` and is
  `Secure`, `HttpOnly`, `Path=/` and has no `Domain`. Over plain HTTP on a
  development host, the cookie keeps working under a name the browser
  accepts there. A session cookie under the old name is not honoured, so
  each person signs in once after the change.
- **AC-71 No secret in a command error.** Given any `vein-api` command,
  when it receives an argument or flag it does not expect, then the error
  names the command and the argument's position, never the argument's
  value.
