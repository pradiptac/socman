# Take a release back

**The images go back. The database stays.** Migrations only add, so the previous release works on the schema of the new one.

1. Is it the release? It began right after it, and the errors in the log are new.
2. Start `api`, `worker` and `web` with the previous images. In a separate installation: the old `RELEASE` in `.env`, then `docker compose -f compose.yml up -d`.
3. `/readyz` answers, sign in once, and look at the errors on the dashboard for ten minutes.
4. Write down what happened. The next release contains the correction.

**Never** `migrate down` in production: it throws data away, and the program refuses.

If data is wrong as well, correct it in the app, so that it is recorded. Only if that is impossible: [disaster recovery](disaster-recovery.md), to the moment before the mistake. It takes everybody's work since then.

## Try it before each release

```sh
make build test-rollback PREVIOUS=<commit or tag of the release that runs now>
```

It starts the previous release on the new schema and runs the browser tests of that release. If they fail, the new migration is not safe: split it in two releases.
