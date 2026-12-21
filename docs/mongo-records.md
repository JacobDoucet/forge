# MongoDB service records

Use the generated API client for actor requests and typed mutations for
authorized edits. See [transactions](mongo-transactions.md) for atomic
guarded mutation steps. Service records are a lower-level persistence API
for trusted code that has already authorized the operation. They do not
run actor validation, RBAC, ABAC, audit hooks or transport handlers. Always
include tenant, identity and current state in the predicate where applicable.
Never expose the store directly to request input.

The example [record fixture](../example/models/object_record_fixture.yml)
opts into a list of typed paths. Only declared patch paths accept changes.
Replacement requires immutable identity. Replacement and deletion are
restricted to internal collections without actors, ABAC or HTTP/MCP methods.
InsertMissingBy requires a unique string key. Generated projections work
with One and Cursor. The caller must close cursors and check iteration errors.

```go
f := record_fixture_mongo.Fields()
rows := record_fixture_mongo.Records(db)
err := mongorecord.Transaction(ctx, db, func(sc mongo.SessionContext) error {
    match := rows.Where(f.ExternalKey.Eq(key), f.Version.Eq(version))
    result, err := match.Update(sc, f.Version.Increment(1))
    if err != nil { return err }
    if result.MatchedCount != 1 { return errStale }
    _, err = rows.InsertMissing(sc, batch)
    return err
})
```

Use a replica set. Transactions use snapshot reads on the primary, journaled
majority writes, a 30 second ceiling and bounded retries. Pass the supplied
session context to every operation. Return an error on failed invariants,
reset any accumulated results on each attempt and publish side effects only
after success. Nested transactions and use during mutation preflight fail.
An unknown commit outcome must be reconciled before replay.

Empty filters and changes fail closed. Matching immutables are added to
Replace predicates including absent optionals. Supply a full record without
a primary key. Upserts require a unique database constraint for the
logical identity. Validate full domain values before writing. InsertMissing
accepts 1–1000 distinct keys, returns only newly inserted ObjectIDs by
input position and leaves existing records untouched. A transaction is
required for all-or-nothing batches. See the [replica tests](../example/apps/backend/compatibility/record_store_test.go).
