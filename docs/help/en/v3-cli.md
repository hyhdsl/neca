# v3 CLI Overview

This page is kept for compatibility; v3 documentation is split by topic.

## Entry Points

- [Quick start](quickstart.md)
- [Installation](install.md)
- [Configuration](config.md)
- [Credentials](credentials.md)
- [CA operations](ca.md)
- [Backup and restore](backup.md)
- [Audit logs](logs.md)
- [Command reference](reference.md)
- [Troubleshooting](troubleshooting.md)
- [Development](development.md)

## Common Commands

~~~bash
neca ss ca adopt
neca ss ca status
neca ss issue alice --profile client
neca ss list
neca ss revoke alice --reason keyCompromise
neca ss+op+wg list
~~~

v3 is CLI-only; TUI/Web are not included. The topic pages are authoritative.
