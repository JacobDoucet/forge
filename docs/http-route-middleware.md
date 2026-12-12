# Generated HTTP route middleware

`http_server.ServeMuxWithRouteMiddleware(client, props, wrap)` and each
generated model's `RegisterRoutesWithMiddleware(props, wrap)` are opt-in
registration APIs. The original registration functions remain available.

The wrapper receives the static registered path pattern and the handler once
during registration. Model registration supplies a model-local pattern such as
`/id/{id}`; server registration includes the model endpoint, e.g.
`/tasks/id/{id}`. Supply any additional application mount prefix separately.
Never use a raw request URL or identifier as a metric label.

The returned handler runs for every matched generated leaf, before request
parsing, actor resolution, and model operations. Returning a nil handler is a
registration error; a nil wrapper selects the legacy behavior. Wrappers must
delegate to the supplied handler to retain normal authentication, authorization,
and business behavior. They own any response-writer instrumentation.

Automatic ServeMux redirects and unmatched routes do not execute the leaf
wrapper. Instrument these with outer middleware using bounded fallback labels.
The wrapper is not a complete HTTP request accounting mechanism by itself.

Actor failures retain the underlying handler's error contract; consumers should
return coded authentication errors instead of untyped errors.
