# Generated Go HTTP actor-resolution contract

The `ResolveActor` callback on generated HTTP handler properties authenticates
the request and returns an actor or an error. Every generated operation
(Search, SelectBy, Create, Update, Delete and Aggregate) interprets that error
through the generated `coded_error` package.

- Missing or invalid credentials should return a typed
  `coded_error.NewUnauthorizedError()` (401 / UNAUTHORIZED).
- If an application distinguishes authenticated access denial, declare a
  custom error in its error specification with `httpStatus: 403`, and return
  the corresponding generated constructor. For example:

  ```yaml
  errors:
    - code: ACTOR_ACCESS_FORBIDDEN
      httpStatus: 403
      message: "Actor access is forbidden"
  ```

- Infrastructure failures and other untyped errors return 500 / UNEXPECTED.
  Wrapped coded errors retain their declared status and code.
- Failed resolution stops before model operations. The original error still
  reaches the configured OnError callback; clients receive the public code,
  not the internal error message.

## Migration

Previously some operations hard-coded 401 regardless of the callback error,
while Search used the coded status. Applications that relied on that
hard-coded response for ordinary Go errors must classify expected
authentication errors explicitly before upgrading and regenerating models.
Do not convert genuine dependency failures to unauthorized responses.
Handwritten handlers are the application's responsibility.

Forge does not add a new reserved FORBIDDEN error code in this patch:
existing specifications may already define their own forbidden error.
