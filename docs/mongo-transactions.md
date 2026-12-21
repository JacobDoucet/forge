# Typed MongoDB transactions

Use `mutation.Commit` when a group of typed updates must succeed or fail together.
For one document, the existing `Mutate` call is simpler. Both APIs reject an
existing Mongo session, including a session without an active transaction.

## Example

The generated example uses `task_api`, `project_api`, `mutation`, and the
generated field packages `mutation/fields/task` and `mutation/fields/project`
(imported here as `tf` and `pf`). Create the clients with
`NewMongoMutationClient` using the same Mongo client. The actor must have
permission for both actions, including the read used by the condition.

```go
result, err := mutation.Commit(ctx,
    task_api.TransactionStep(tasks, actor, task_api.MutationRequest{
        ID: taskID,
        Operations: mutation.New(tf.Field_Counter32().Increment(1)),
    }),
    project_api.TransactionStep(projects, actor, project_api.MutationRequest{
        ID: projectID,
        Where: mutation.Where(pf.Field_Name().Eq("pending")),
        Operations: mutation.New(pf.Field_Name().Set("started")),
    }),
)
switch result.Outcome {
case mutation.TransactionCommitted:
    // Results are durable, in request order. An error here is a post-commit hook error.
case mutation.TransactionRejected:
    // Check the input, permissions, client configuration and topology.
case mutation.TransactionAborted:
    // No commit. ErrNotMatched may mean a stale guard, an absent record or a scope mismatch.
case mutation.TransactionUnknown:
    // Reconcile before any new request. A prior commit might have succeeded.
}
```

## Contract

- Supply 1–100 steps from generated Mongo mutation clients sharing one
  `*mongo.Client`. Clients can address different collections. Each step uses
  its generated schema, permissions, actor trace and conditional update.
  Keep actors and requests stable until the call returns. The transaction
  exposes no raw BSON, arbitrary session or application retry callback.
- Use a transaction-capable replica set or sharded cluster supporting
  `hello`, sessions and pipeline updates. Provision collections and indexes
  in advance. The runner uses primary reads, snapshot isolation and
  majority acknowledgement with journaling at commit. Standalone MongoDB
  is rejected. No fallback writes are issued.
- Each update must match exactly one document. A matching no-op succeeds.
  A missed condition aborts every step and returns `mutation.ErrNotMatched`.
  Counts are available only for `TransactionCommitted`. The caller cannot
  infer which authorization or data condition produced a miss.
- Before hooks are preflight transforms, called at most once per step outside
  the session. They must honor cancellation, tolerate later rejection and
  avoid external effects. Nested `Commit` and generated `Mutate` calls
  using the before-hook context or a derived context return `ErrUnsupported`.
  Forge cannot roll back external I/O, legacy CRUD calls or work started
  with an unrelated context. Existing legacy-hook opt-in and post-transform
  reauthorization still apply. Encode state-dependent invariants in the
  atomic conditions. Freeze the filter, update and audit timestamp before
  retrying. After hooks run in order outside the session only on confirmed
  commit. A failing hook returns a `PostCommitError` and leaves the commit
  intact. Use an outbox for notifications that must survive a process exit.
- The earlier of the caller deadline and 30 seconds bounds database work.
  Cleanup of a failed attempt may use up to two extra seconds. A transient
  transaction abort permits up to eight total attempts with jittered
  exponential backoff. An uncertain commit labelled
  `UnknownTransactionCommitResult` permits up to five calls to commit on
  the same transaction, including the first call. The driver may also
  retry internally. Unresolved commit errors return `ErrUnknownOutcome`
  without replaying the batch or invoking after hooks.
- Avoid replaying increments after an unknown outcome. Store a durable
  operation ID under a conditional guard if callers need to reconcile or
  retry. This API covers typed updates only. No inserts, deletes or
  caller-provided read callbacks participate.

## Local verification

Run `task test:mongo` for standalone compatibility and `task test:mongo:replica`
for the private MongoDB 7 replica set. The latter runs on Linux with Docker,
a Unix socket and no published ports. Test failure injection is confined to
that container. To compare two standalone updates against one two-step
transaction, regenerate the example and run

```bash
bash scripts/test-mongo-replica.sh -bench '^BenchmarkTransaction$' -benchtime=100x -benchmem
```

The benchmark increments one field and sets another to a stable value.
A single-node comparison includes the transaction topology check and
excludes network distance and replication lag. Measure representative
workloads on a staging cluster before making capacity decisions.
