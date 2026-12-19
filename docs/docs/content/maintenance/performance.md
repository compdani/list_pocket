# Performance

List Pocket is built to be highly performant and can handle millions of subscribers with minimal system resources.

As the **SQLite** database (managed by embedded PocketBase) grows—with a large number of subscribers, campaign views, and click records—counting records and aggregating statistics can slow down. For instance, loading admin pages that do these aggregations can take tens of seconds if the database has millions of subscribers.

- Aggregate counts and statistics on the landing dashboard.
- Subscriber count beside every list on the Lists page.

On installations with millions of subscribers, where those pages do not load instantly, turn on **Settings → Performance → Cache slow database queries**.

## Slow query caching

When this option is enabled, dashboard counts and list subscriber counts are no longer computed on every request. Instead they are stored in the `listpocket_stats_cache` collection and refreshed on a crontab (default: `0 3 * * *`, 3 AM daily). Use [crontab.guru](https://crontab.guru) to generate an expression.

Dashboard **charts** stay live (they are timezone-dependent) and are aggregated in SQL.

Bulk subscriber import also refreshes the cache when it finishes.

## Maintenance (SQLite)

Scheduled maintenance runs `PRAGMA optimize=0x10002` to consider statistics for all tables, `PRAGMA incremental_vacuum(1000)`, and a passive `PRAGMA wal_checkpoint(PASSIVE)` to keep the WAL bounded. Each vacuum pass can reclaim up to 1,000 pages when SQLite uses `auto_vacuum=INCREMENTAL`. On databases with other `auto_vacuum` modes SQLite can reuse freed pages, but this job will not shrink the file. Schedule a separate offline maintenance window if you need a full database rebuild.

At 03:15 each day, List Pocket removes sent and skipped ledger entries older than 14 days for finished and cancelled campaigns. Cleanup commits at most 5,000 deletions at a time and keeps the campaign totals.

## Campaign recovery

If the server has been overloaded, start with `--passive` before the PocketBase subcommand to inspect campaigns without starting the campaign scheduler or workflow workers. Check campaign errors, pause affected sends and resolve provider or template failures before resuming. Installing the ledger indexes can take time on large databases. Back up the database and allow for migration time on the first start.
