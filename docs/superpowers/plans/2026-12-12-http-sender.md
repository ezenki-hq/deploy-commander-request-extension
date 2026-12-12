# HTTP Sender Manager Implementation Plan

> Use `superpowers:executing-plans` in Luna. Keep completed checks and any blockers in this document so this work can resume at the remaining tasks.

**Goal** — Ship a native Deploy Commander extension through which managers can request hostname approvals and send synchronous public HTTP and HTTPS requests.

**Architecture** — A published installer interface configures a single standard runner deployment. The Go service embeds the installed React interface, handles signed extension calls, and stores domain policy in the sender's Commander-assigned database.

**Stack** — Go, React, TypeScript, Vite, Tailwind, the Deploy Commander Manager SDK and Connection Block, Commander-managed SurrealDB, Docker, and the standard runner.

**Design** — [HTTP Sender Manager design](../specs/2026-12-12-http-sender-design.md).

## Scope for future sessions

The lifecycle corrections in Task 5 have local test coverage. If development resumes in Luna, use the existing verification results and run checks for any new changes.

The user confirmed that there is no live Commander and asked to stop trying to verify against one. Do not search for a Commander endpoint, credentials, session, or containers, and do not retry live verification. Commander-specific checks are recorded in the deferred section at the end of this plan; they are outside the current goal's completion gates. Revisit them only when the user explicitly requests live verification and provides a target. A goal continuation alone does not reopen them. Keep deferred results distinct from local test and build results.

The local implementation, automated tests, static checks, and available build checks are the current goal's completion scope. Browser interaction testing is also deferred because this environment has no browser binary; it does not require a live Commander and must not trigger Commander discovery.

## Global constraints

- Keep the sender under the same manager UUID across installation and update. Use the four existing integration surfaces for interface RPC, connection approval, extension calls, and the manager database.
- Commander limits each call to 10 seconds and 1 MiB each way. Default the backend budget to nine seconds and decoded body caps to values that fit the entire encoded envelope, including Commander base64 response encoding. Allow validated, lower settings and account for the serialized size of every result. There is no sender-imposed per-manager concurrency cap.
- Use a single synchronous service. Persist domain policy and bounded replay claims in Commander. Use platform connection secrets for credential handoff. Keep request data out of logs, storage, and run metadata.
- Report missing native platform capabilities with the observed contract and reproduction steps. Do not declare an unavailable live integration check passed.

## 1. Confirm platform contracts and scaffold the two interfaces

**Files** — `go.mod`, `package.json`, `package-lock.json`, `installer/`, `web/`, `shared/`, `.gitignore`.

- [x] Check published Manager SDK and Connection Block compatibility against `MANAGER_SDK_USAGE.md`, `MANAGER_INTERFACE_GUIDE.md`, the installed package declarations, and both production builds. The implementation uses the documented `Wire`, core actions, extension actions, run event source, and manager-mode Connection Block request APIs. The selected runner `latest` digest was pulled and recorded as `sha256:4ef7e3cef35c0ad725b9a77c55d555e7eeedddf713025b3add7e210882ed7077` on 2026-12-12.
- [x] Create separate Vite entries for the installer and management view with one stable Commander wire per mount and cleanup on unmount. Use relative production asset paths for Commander embedding. Use the SDK stylesheet where required and Tailwind for the installed view. Keep shared connection and deployment components reusable from both entry points.
- [x] Verify both production browser builds and TypeScript checks with `npm ci`, `npm run check`, and `npm run build`.

## 2. Implement the Commander database client and persistent policy

**Files** — `internal/commander/client.go`, `internal/commander/client_test.go`, `internal/domains/store.go`, `internal/domains/store_test.go`, `internal/domains/hostname.go`, `internal/domains/hostname_test.go`.

- [x] Add tests for the authenticated `/database/query` request, bound parameters, per-statement errors, and content-free diagnostics. Add store tests for fresh and repeated schema initialization, concurrent registration with a composite key, status preservation across re-registration and reopen, exact hostname matching, isolation, and stale status changes.
- [x] Implement the native Manager API client with an explicit configured origin, per-call context, and sanitized errors. Check readiness and initialize the owned schema idempotently before serving. Implement `Register`, `ListForManager`, `Remove`, `IsApproved`, `ListForAdmin`, `Transition`, and `ClaimRequest` with bound SurrealQL and database-enforced uniqueness. Use insert-if-absent semantics for registration, compare-and-set for status, and atomic insertion for replay claims. Expire replay records based on the last acceptable time for their signed timestamp and prune expired claims during authenticated traffic.
- [x] Normalize DNS hostnames to lower-case IDNA ASCII and strip a single root dot. Test equivalent spelling, malformed hostname and IP input, subdomains, and distinct manager UUIDs. Run `go test ./internal/commander ./internal/domains`.

## 3. Implement outbound HTTP execution

**Files** — `internal/outbound/sender.go`, `internal/outbound/destination.go`, `internal/outbound/headers.go`, `internal/outbound/sender_test.go`, `internal/outbound/destination_test.go`.

- [x] Add deterministic tests for escaped path and query preservation, explicit ports, text and binary data, repeated headers, standard request methods, one attempt only, certificate validation, redirects, origin errors, request and response body boundaries, and deadline cancellation. Use fixture-controlled resolution and dialing in tests.
- [x] Implement `outbound.Sender.Send(ctx, request)` for absolute HTTP and HTTPS URLs using a `method`, `headers`, and optional `{encoding,data}` body. Enforce the configured decoded request cap before dialing, and bound response headers and streamed body reads. Preserve multivalue end-to-end headers and raw response bytes, including content encoding. Support normal origin methods and reject CONNECT, protocol upgrades, and methods or headers that could alter routing or HTTP framing.
- [x] Validate and dial exact numeric DNS results. Block local, private, nonpublic, reserved, mapped, transition, and known cloud metadata/control-plane addresses using verified address classifications. Reject mixed public and blocked DNS answers. Preserve the original URL authority for HTTP and TLS, bypass proxy environment variables, avoid implicit transport retries, and return the original redirect response. Test invalid and rebinding DNS results, IPv4/IPv6 special ranges, localhost names, proxy and connection headers, Host, and public addresses on nondefault ports.
- [x] Verify with `go test ./internal/outbound` and run the transport and store suites under `go test -race ./...`.

## 4. Expose the signed extension and the management API

**Files** — `internal/extension/handler.go`, `internal/extension/handler_test.go`, `internal/admin/handler.go`, `internal/admin/handler_test.go`, `cmd/http-sender/main.go`, `cmd/http-sender/main_test.go`.

- [x] Test wrong/missing signatures, tampered raw bytes, malformed envelopes, stale and future timestamps, parallel replay, wrong target manager, same-manager calls, and manager IDs injected through operation payloads. Test admin versus ordinary user, wrong manager, absent human claims, and unknown roles.
- [x] Implement the signed POST endpoint at `/commander/extensions/sender`. Bound the raw body to 1 MiB, authenticate it with `X-Commander-Extension-Signature`, enforce the 60-second timestamp window, and claim the request ID before dispatch. Bind `registerDomain`, `listDomains`, `removeDomain`, and `sendRequest` only to the signed caller. Paginate domain lists with bounded page sizes. Read the current approval immediately before outbound work and fail closed on Commander database errors. Verify revocation with two sequential requests and verify more than ten concurrent requests from the same caller reach normal execution.
- [x] Return `{ok:true,result:{status,headers,body}}` for completed origin responses with base64 bodies. Return `{ok:false,error:{code,message}}` for failures and use extension HTTP statuses for authentication, validation, approval, availability, and network errors. Check the encoded result against the wire budget before writing any part of it.
- [x] Add an explicit regression test proving request secrets and resolver diagnostics never appear in logs or execution errors.
- [x] Implement the separate management list and state mutation routes. Validate the browser's sender-scoped bearer with native token inspection. Require a verified human administrator. Cap and validate inputs, apply compare-and-set status updates, and return clean errors. Expose a service readiness route and startup self-probe for the distroless runner health check. Verify with `go test -race ./...`.

## 5. Implement installer and update/teardown lifecycle

**Files** — `shared/deployment.ts`, `shared/deployment.test.ts`, `shared/CommanderConnection.tsx`, `shared/DeploymentActions.tsx`, `installer/src/main.tsx`, root `deploy-commander.json`.

- [x] Test runner payloads and the lifecycle action selector. Each install/update uses the same stable service key, UUID-derived DNS alias, configured sender image version, standard runner, the approved Commander network connection reference, service health test, and redirect. Verify that inputs and serialized payloads expose only secret references. Teardown uses the main queue action with no metadata.
- [x] Request Commander approval through the Connection Block with a native `{kind:"sender",url,metadata}` extension registration. Derive the endpoint from the current manager UUID and stable service alias. Reconcile existing approval on reload with the wire and verify that `caller.getExtension(managerId)` still reports this manager's exact `sender` endpoint before rehydrating a saved connection. Use the approved API origin and the native `[[secret:connection:...]]` interpolation for the Commander password and signing key. Configure the service readiness test to check database availability before the redirect is published.
- [x] Implement installer install, update, and teardown through the standard runner on Commander's default queue. Preserve the native Commander connection and database on update. Implement owner-scoped connection cleanup after a completed teardown and a retry action in the installer.
- [x] Render the shared deployment controls in both `installer/src/main.tsx` and `web/src/main.tsx`. `DeploymentManager` uses each entry point's wire, manager ID, and Commander approval. The installed manager now exposes Update and Remove after redirect. Existing deployment payload tests and the shared component's production build pass.
- [x] Verify Update and Remove through the shared deployment dispatch used by the installed manager with a recording SDK wire. The tests assert one native `start` RPC on the default queue for setup, update, and teardown, the standard runner, required setup/update metadata, and metadata-free teardown.
- [x] Fix accepted-run reconciliation. An accepted run remains tracked until an authoritative lookup returns that ID. Stale history and delayed lookups for other IDs are ignored, named-queue results are ignored, and terminal runs cannot be regressed by a later stale response. Regression tests in `shared/run-state.test.ts` cover accepted ID matching, named queues, and settled run behavior. Polling checks terminal results after a missed event.
- [x] Preserve teardown cleanup in the shared controls. Delete the owner-scoped connection only after the matching teardown run completes, provide a retry action after reload, and lock lifecycle actions during cleanup. Existing teardown selector and connection rehydration tests pass. Live extension retirement remains in the target Commander check below.
- [x] Verify native connection deletion dispatch uses the owner-scoped SDK wire and exact connection ID. Test that a completed teardown offers retry after reload, a failed deletion retains retry, successful deletion hides the action, and a failed teardown does not offer deletion. Actual extension retirement remains in the target Commander check below.
- [x] Run `npm test` (6 files, 26 tests), `npm run check`, and `npm run build` after the shared lifecycle changes.

## 6. Complete the installed management interface

**Files** — `web/src/main.tsx`, `web/src/DomainApprovals.tsx`, `web/src/DomainApprovals.test.tsx`, `web/src/styles.css`.

- [x] Test manager/domain/status filter combinations. The SDK browser entry and connection block are covered by build/type checks.
- [x] Use the existing wire and token manager for authorization. Build a responsive Tailwind view for pending, approved, and denied registrations, with approve, deny, revoke, and return-to-pending actions. Use server-side filtering where the registry can perform it and use SDK-supported manager details for names. Include clear focus, loading, empty, and error states. Keep deployment and approval actions appropriately gated.
- [x] Test manager names and UUID fallback, UI loading/empty/error states, connection status, permitted actions, stale response handling, and unauthorized API access. Live browser interaction testing remains in the next item.
- [x] Verify the browser production bundles for both interfaces with production builds and the latest manager container smoke.

## 7. Build, document, and verify the release

**Files** — `Dockerfile`, root `deploy-commander.json`, `.dockerignore`, `build.sh`, `README.md`, `docs/integrations/HTTP_SENDER_MANAGER.md`.

- [x] Build the Go service with embedded manager assets and `gcr.io/distroless/static-debian12:nonroot` as the runtime base. Publish the installer as a static frontend through the native interface CLI, not as a container image. The packaging correction is recorded in [the packaging plan](2026-12-12-http-sender-packaging.md): build `ezenki/deploy-commander-request-extension:latest` for `linux/amd64` and `linux/arm64`, exporting an OCI archive locally by default and pushing one image index only with `PUBLISH=1`.
- [x] Document discovery with `createExtensionActions`, all operation metadata and result shapes, both base64 layers where applicable, approval and status transitions, effective size and timeout limits, SSRF policy, TLS behavior, origin HTTP errors, and deployment steps.
- [x] Run `go test -race ./...`, `go vet ./...`, `npm ci`, `npm test`, `npm run check`, `npm run build`, `bash -n build.sh`, and the local multi-platform OCI archive build for the full-stack image. Installer publication is handled separately through the native interface CLI; there is no installer image.
- [x] Before the packaging correction, smoke-test embedded asset paths, the nonroot backend, and container health. The versioned backend started against a mock Commander on a user-defined Docker network; `/health`, the runner TCP health probe, `/manager.html`, its JS asset, and the root redirect all passed. Image metadata confirms UID 65532. After the reload-path update, the prior `ezenki/http-sender-manager:resume-verify` image was started against a mock Commander and returned `/health` 204, `/manager.html` with relative asset references, and its current manager bundle 200; its image metadata still confirms UID 65532. Current packaging verification is tracked in the [packaging plan](2026-12-12-http-sender-packaging.md).
- [x] Compare actual code and artifacts against all local implementation tasks in this plan. Commander and browser checks are listed as deferred below and do not block local completion.

## Deferred verification (not current goal completion gates)

These checks require an external Commander target, a Commander and runner lifecycle, or a browser binary. Do not attempt them during ordinary goal continuation.

- Verify target `/auth/inspect` claims for ordinary users, administrators, called interfaces, and service credentials. Confirm that direct writes to the sender database are restricted to authorized actors, including through the embedded wire. Record Commander version and results in the integration guide.
- Exercise the store against Commander's manager database. Verify approval authorization before enabling production approvals.
- Verify reloads, competing runs, and acceptance before run history catches up through the live installer interface.
- Verify actual extension retirement after runner teardown and native `deleteConnection`.
- Exercise install, discovery, signed caller identity, registration, update persistence, teardown effects, and redirect-clearance failure with separate caller, operator, and nonoperator identities. Record runner and Commander versions.
- Complete responsive keyboard and interaction passes on both interfaces in a browser.
