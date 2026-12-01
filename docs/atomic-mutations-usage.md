Index | [Design and implementation contract](atomic-mutations-design.md)

# Atomic mutations (v1.2.0 beta)

Upgrade the Forge generator pin to `v1.2.0-beta.1`, install that exact version, and regenerate using your normal workflow. Existing client interfaces, constructors and update hooks remain available. First verify the upgrade with unchanged application code before adopting new capabilities. The intentional legacy ABAC list authorization fix rejects lists containing unauthorized values instead of rejecting fully authorized lists. Review any existing dependencies on the old erroneous behavior.

## Opt in

For a generated Task model, for example, import the generated `task_api`, `mutation`, and `mutation/fields/task` packages from your configured Go package root. With the authenticated actor, Mongo database and document ID already available:

```go
client, err := task_api.NewMongoMutationClient(db, task_api.MutationHooks{})
if err != nil {
    return err
}
req := task_api.MutationRequest{
    ID: id,
    Where: mutation.Where(mutation.Not(taskfields.Field_Tags().Contains(actionID))),
    Operations: mutation.New(taskfields.Field_Tags().AddToSet(actionID)),
}
result, err := client.Mutate(ctx, actor, req)
```

This example assumes `taskfields` is an alias for the generated Task field package and `actionID` is a string. All predicates and operands are model-scoped and use the original persisted document. Use a dedicated action marker and compare-and-set predicates when a retry must not undo a later write. Never assume an arbitrary mutation is idempotent. For a structured reservation retry, append the original reservation using the generated `AppendOriginal` operation and assign the replacement in the same request, guarded by the original attempt ID, outcome and history bound. Use the generated `SetProjected_*` helper when the replacement needs an explicit sparse projection.

## Handle results explicitly

- Modified and Unchanged are acknowledged results, not an invitation to retry blindly.
- NotMatched means no authorized matching document satisfied all guards; it does not distinguish missing, unauthorized, stale or malformed state. The Conflict and NotFound constants do not imply that this API currently emits distinct diagnoses.
- Unknown means persistence may have occurred. Reconcile against an authorized primary/majority read of the authoritative record and action marker before any guarded replay.
- Rejected means local validation or authorization failed before submission. A post-commit hook error can accompany an acknowledged result; retain that result.

New mutation clients require root read and write authorization and the corresponding field permissions. Existing update hooks are not automatically invoked by the new API; migrate them explicitly or acknowledge the difference when opting in. Do not route untrusted callers directly to low-level compiler/persistence packages. No automatic application-level retries, upserts, cross-document transactions or explicit Mongo session contexts are supported by this mutation API. Use MongoDB 5.0+ for the new expression-based capability; the integration suite runs on MongoDB 7. Legacy consumers do not need a data migration solely to opt out. New nested indexes require normal index deployment and validation against existing data. Nested unique lookups use primary/majority reads and exact binary comparisons, independent of collection collation.

## Protected authority fields

Actor roles, tenant references and similar protected fields cannot be changed by
`Mutate`. A model may explicitly opt in with an `authority` block and then use
the generated `MutateAuthority` compare-and-set API, which reuses the results
described above (a stale revision is `NotMatched`). See
[Authority field mutations](authority-mutations.md).

## Beta validation

Run generator tests and fresh example generation, then independently regenerate the downstream application's existing schema and run its ordinary CI without handwritten changes. Separately test adoption of mutation operations and authorized recovery against real application workflows. The beta is not a claim that all downstream behavior is already validated. Pin the published beta explicitly; use a stable release only after these gates pass.

## Classification-style migration (illustrative generated schema)

For a model with integer category IDs, string action markers, a status enum, an effective timestamp, and error fields, the previous read/replace or custom pipeline becomes a single typed request. The field accessor names below assume that illustrative schema; use the actual generated names and status enum values in your application. The caller must still validate the action, category and allowed provenance before submission.

```go
unclassified := mutation.And(
    mutation.Or(
        fields.Field_Categories().IsMissing(),
        fields.Field_Categories().IsNull(),
        fields.Field_Categories().LengthEq(0),
    ),
    mutation.Or(
        fields.Field_ClassificationStatus().IsMissing(),
        fields.Field_ClassificationStatus().IsNull(),
        fields.Field_ClassificationStatus().In("", status.Pending, status.ClassificationError),
    ),
)
req := domain_api.MutationRequest{
    ID: domainID,
    Where: mutation.Where(mutation.Not(
        fields.Field_AppendedActionIds().Contains(actionID),
    )),
    Operations: mutation.New(
        fields.Field_Categories().AddToSet(categoryID),
        fields.Field_AppendedActionIds().AddToSet(actionID),
        fields.Field_ClassificationUpdatedAt().Max(effectiveAt),
        fields.Field_ClassificationStatus().SetIf(unclassified, nextStatus),
        fields.Field_ClassificationErrorReason().SetIf(unclassified, ""),
        fields.Field_HasError().SetIf(unclassified, false),
    ),
}
result, err := client.Mutate(ctx, actor, req)
```

Both status changes and error clearing inspect the same original state, not the new categories. Distinct actions adding the same category still record distinct action IDs. A stale effective timestamp cannot reduce the stored timestamp. The exact application eligibility/provenance policy must be preserved; this is an illustrative translation, not a drop-in application patch. Existing malformed non-null data fails closed; existing unrelated duplicate entries are preserved rather than silently deduplicated.

On Unknown or NotMatched, inspect the action's own marker through an authorized authoritative primary/majority read, not category membership or a shared timestamp. If present, reconcile that action as applied even if a later action removed the category. If absent, decide whether guarded replay is permitted by current business state; do not infer absence or conflict merely from zero matched documents. A lookup after the write is a new observation, not proof of what happened at the original write. A generated authoritative ID lookup and separately authorized diagnostic capability are tracked in https://github.com/JacobDoucet/forge/issues/18; until available, application-owned authorized recovery reads remain necessary. This is a deliberate limitation of the beta.

For a full-classification replacement, use Replace on categories with an appropriate original-state CAS and AddToSetWithOriginal on the ledger to preserve a previous singular action marker when assigning the new one. Do not replace a ledger from a stale snapshot.

## Validation refinements

Required arrays cannot be emptied by Remove: the resulting length is checked atomically, including during concurrent removals. A sparse projected replacement validates the encoded included values and required children of each included object, while allowing omitted optional objects. Nested unique lookups reject explicit Mongo sessions, as mutations do, rather than silently accepting a potentially transaction-local read.
