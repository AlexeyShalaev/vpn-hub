# Events

The **Events** section is a log of what happens in the panel: sign-ins, access given and revoked, configs downloaded,
people joining groups. It helps you see who did what.

![Events: a log of sign-ins, issued configs and access changes](../assets/screenshots/events.png)

## What it shows

- The **event** with a readable label (signing in, issuing a config, joining a group, revoking
  access, adding or removing a passkey, archiving a server and restoring it, and others),
  the **actor** (who did it), the **time** and the object concerned.
- **Filters** by type of event and range of dates.

An owner sees events about their own resources, an administrator sees those of the whole instance. How long the log is
kept is set by the variable `VPNHUB_AUDIT_RETENTION_DAYS` (90 days by default): see
[environment variables](../deploy/configuration.md).
