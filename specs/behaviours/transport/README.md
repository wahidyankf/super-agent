# Transport behaviours

Rules that the Outline, Kiwi, and Jira adapters share: HTTPS only, no redirects, bounded waits, bounded replies, bounded
retries, and one request at a time.

## Files

- [https-and-limits.feature](https-and-limits.feature): the transport rules, each checked against a local stub server.
- [test-seam-settings.feature](test-seam-settings.feature): the startup checks of the three test seams, with their
  variables and refusals. The scenarios use a fake CA reader, so they run at the unit and integration levels.
