Index | [Atomic mutations usage](atomic-mutations-usage.md) | [Design](atomic-mutations-design.md)

# Authority field mutations (Forge #43)

Authority fields are protected fields that decide what an actor may do or see:
actor roles, tenant (ABAC) references, account or group references, capability
lists and ceilings. Typed atomic mutations (#7) treat them as read-only. This
extension lets a model explicitly opt in to changing them with a conditional,
compare-and-set (CAS) update. Several individually valid concurrent updates can
then never combine into an invalid state.

The feature is generic: it adds no application concepts and no raw database
write path.

## Opt in

Add an `authority` block to the object. Without it nothing changes: the fields
stay protected and no authority API is generated.

```yaml
- name: User
  actor: { ... }
  collection: [{ type: mongo, name: users }]
  fields:
    - name: authorityRevision
      type: int64
    - name: ceiling
      type: CapabilityCeiling
      permissions: # field-level permissions still apply
        write:
          - rbac: Super
  authority:
    write: # privileged roles that may perform authority mutations
      - rbac: Admin
    revision: authorityRevision # integer CAS token
    fields: # top-level persisted fields that become writable
      - actorRoles
      - tenantId
      - accountId
      - groupId
      - allowedScopes
      - ceiling
```

Validation (at generation time) rejects: no mongo collection, no `fields`, no
`write` roles, no `revision`, `write` entries that are ABAC-scoped (see
[Security invariants](#security-invariants)) or unknown roles, duplicate or
unknown fields, the revision listed in `fields`, a revision that is not
`int`/`int32`/`int64`, immutable or field-permissioned, and fields that can
never be authority fields: `id`, immutable, audit (`created`, `updated`,
`updatedBy*`), nested paths, key/value maps and nested lists.

## Generated API

For a model with an `authority` block the generator additionally emits:

- `userfields.AuthorityField_<Name>()` write descriptors for each listed field
  and `AuthoritySetProjected_<Name>(value, projection)` for object fields. The
  `Field_<Name>()` read descriptors remain available for `Where` conditions.
  The revision is exposed only as a read descriptor (`Field_AuthorityRevision()`).
- `user_api.AuthorityMutationRequest` with `ID`, `ExpectedRevision`, optional
  `Where` and `Operations`.
- `user_api.AsAuthorityMutationClient(client)` returning an
  `AuthorityMutationClient` with `MutateAuthority(ctx, actor, req)`.
- `MutationHooks.AfterAuthority`, run after the attempt and outside the write.

```go
base, _ := user_api.NewMongoMutationClient(db, user_api.MutationHooks{})
client, _ := user_api.AsAuthorityMutationClient(base)

res, err := client.MutateAuthority(ctx, adminActor, user_api.AuthorityMutationRequest{
    ID:               targetID,
    ExpectedRevision: 3,
    Operations: mutation.New(
        userfields.AuthorityField_ActorRoles().Replace(actor_role.Model{Role: enum_role.TenantMember, TenantId: "t-b"}),
        userfields.AuthorityField_TenantId().Set("t-b"),
        userfields.AuthorityField_GroupId().Unset(), // clears an optional reference
        userfields.AuthoritySetProjected_Ceiling(ceiling, capability_ceiling.Projection{MaxLevel: true}),
    ),
})
```

Authority operations and ordinary operations are separate types. Mixing them in
one request, writing an authority field through `MutationRequest`, targeting
the revision, or requesting authority mutation on a model without an
`authority` block does not compile. The runtime enforces the same rules for
requests that bypass the typed API.

## Semantics

- One `UpdateOne` with a pipeline update: all operations and the revision
  increment succeed or fail together.
- The filter requires the persisted revision to equal `ExpectedRevision`. A
  missing revision field is generation `0` so existing records can be adopted
  without a migration. `ExpectedRevision` must not be negative.
- The revision is incremented in the same update that changes the fields.
  Integer storage width is preserved.
- Outcomes reuse the existing contract. A stale revision, failed `Where`
  condition, missing record or an ABAC scope mismatch all report
  `OutcomeNotMatched` with nothing written; `OutcomeRejected` (wrapping
  `ErrUnauthorized` or `ErrInvalid`) means the request failed before
  submission. Callers re-read the record and retry deliberately; the API does
  not retry automatically.
- Operations evaluate against the original document. Nested values use the same
  explicit projection rules as other typed mutations, so unprojected child
  fields are not persisted.
- Audit stamps (`updated`, `updatedBy<ActorType>`) are applied in the same
  update with the server time, attributed to the authenticated actor.
- No upserts, sessions or cross-document transactions. Write concern is
  `w:majority` with journaling.

## Security invariants

1. **Explicit opt-in.** Only fields listed in `authority.fields` can be changed,
   and only through the authority API. `immutable`, `id`, audit and
   ABAC-bound fields outside the list stay protected.
2. **Privileged callers only.** The actor must hold one of the `authority.write`
   roles (Super always qualifies), in addition to ordinary object-level read
   and write authorization. Roles are matched literally; `extends` is not
   expanded (fail closed).
3. **No ABAC-scoped authority grants.** A tenant-scoped role cannot change
   authority fields, because a tenant reference or role change could move the
   record out of the actor's scope, which an atomic filter cannot prove.
4. **ABAC scope is still enforced** on the pre-image: an actor can only
   modify records inside their grants, and out-of-scope records are
   indistinguishable from missing ones.
5. **Field-level permissions apply.** Each targeted field must also pass its
   own read and write rules (for example `ceiling` above requires Super).
6. **No self-escalation.** An actor cannot authority-mutate their own record.
   The check is repeated in the database filter, so it cannot be raced.
   (Super is exempt because it already has unrestricted access.)
7. **Atomic compare-and-set.** Authorization, conditions and the revision guard
   evaluate against the same document version as the write.
8. **Backward compatible.** Models without the block generate no authority
   code, and ordinary `Mutate` requests never touch the revision.

## Operational notes and limitations

- The legacy generated `Update`/HTTP/MCP paths are not revision-aware and can
  still write fields they are permitted to write, without advancing the
  revision. Restrict them with field-level permissions or avoid exposing the
  authority fields there when the CAS guarantee matters.
- A revision guards only the document being updated. Invariants spanning
  several documents still need a separate design.
- Hooks are outside the write and are not exactly-once.

## Alternatives considered

- **A flag on `Field_*` operations in the ordinary request.** Rejected: it
  makes protection a runtime property and weakens the default.
- **Allowing ABAC-scoped authority writers.** Rejected for now; documented as an
  open question below.
- **Per-field revisions.** Rejected: concurrent writers to different authority
  fields could jointly violate an invariant, which is exactly the case a single
  document-level token prevents.
- **Raw Mongo writes in applications.** Explicitly not supported.

## Open decisions for review

1. Whether the legacy `Update` path should refuse writes to fields listed in
   `authority.fields` for models that opt in.
2. Whether scoped (ABAC) delegated administration should be supported, which
   would require proving post-update scope membership.
3. Whether role `extends` should be honored by the authority gate.
