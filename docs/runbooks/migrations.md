# A migration failed

`migrate up` stops with an error, or reports that the last migration failed part-way. The version still running
is not affected, because each migration file is one transaction. Do not start the new version.

1. Read the error of `migrate up`. `migrate version` shows the version that failed, marked as failed.
2. Check that nothing of it was applied. A file that contains `CREATE INDEX CONCURRENTLY` or its own `COMMIT`
   is the exception: undo by hand what it created.
3. Connect as `communityos_owner` and record the last version that worked, here 7:

   ```sql
   UPDATE public.schema_migrations SET version = 7, dirty = false;
   ```

   If the very first migration failed, empty the table instead: `DELETE FROM public.schema_migrations`.

4. Correct the cause. If the file has never succeeded anywhere, edit it. Otherwise write a new migration.
5. Run `migrate up` again.

Never use `migrate down` on data you need: it drops tables. Production refuses it.
