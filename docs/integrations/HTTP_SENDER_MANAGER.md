# HTTP Sender Manager

HTTP Sender is a Deploy Commander extension with kind `sender`. Other managers discover it through the Manager SDK, request exact hostname approval, and send synchronous HTTP or HTTPS requests through the approved service.

## Discover and call

```ts
import { createExtensionActions } from "@ezenki/deploy-commander-manager-sdk-core";
const extensions = createExtensionActions(wire);
const page = await extensions.getExtensions({ kind: "sender", limit: 25 });
const response = await extensions.callExtension(page.items[0].manager_id, {
  operation: "registerDomain", domain: "api.example.com",
});
```

Commander authenticates the manager, binds its UUID into the signed request envelope, and returns the extension response status and base64-encoded JSON body. Decode that envelope body before reading the result. The sender independently validates the HMAC-SHA256 signature over the original bytes, the 60-second timestamp, the extension manager ID, and request ID. Requests are single-use. Do not include a manager ID in operation metadata.

## Operations

All operation payloads include an `operation` string. Domain registration is keyed by authenticated caller UUID and canonical IDNA hostname. Registrations begin `pending`. Repeating registration preserves status. A root domain and each subdomain have separate registrations. Scheme, port, path, and query do not affect approval. Calling managers list and remove only their own registrations. The sender manager cannot call its own extension.

`registerDomain` accepts `{operation,domain}` and returns the registration record. `listDomains` accepts `{operation,limit?,offset?}` and returns the caller's records with `pending`, `approved`, or `denied` status. `removeDomain` accepts `{operation,domain}` and returns `{removed:true}`. `sendRequest` accepts:

```json
{
  "operation": "sendRequest",
  "request": {
    "url": "https://api.example.com/v1/items?cursor=next",
    "method": "POST",
    "headers": {"Content-Type": ["application/octet-stream"]},
    "body": {"encoding": "base64", "data": "AAH/"}
  }
}
```

Body encoding is `text` or `base64`. A completed origin response returns `{status,headers,body,encoding:"base64"}`. This includes origin 3xx, 4xx, and 5xx responses. Extension failures use `{ok:false,error:{code,message}}`. Commander-level failures are returned by the SDK separately. The response body uses base64 to preserve binary bytes. Commander wraps the entire result in its own base64 response.

`sendRequest` requires an absolute `http:` or `https:` URL. Methods use HTTP token syntax; `CONNECT` is rejected. Headers are arrays so repeated values remain distinct. The body is optional and is either UTF-8 text (`{"encoding":"text","data":"..."}`) or base64 (`{"encoding":"base64","data":"..."}`). Unsupported protocols, invalid headers, blocked destinations, and over-limit request bodies return `400`; missing approval returns `403`; Commander database failures return `503`; DNS, TLS, connection, and oversized-origin-response failures return `502`. An origin HTTP error is still a completed response and remains inside `result`.

## Limits and network policy

Commander imposes a 10-second deadline and 1 MiB maximum request and response for each extension call. The sender's outbound request deadline defaults to nine seconds. Decoded request bodies default to 720 KiB and response bodies to 400 KiB. The signed JSON response is capped at 700 KiB because Commander base64-encodes that whole body into its response envelope. These defaults leave room for JSON, request headers, response headers, and both base64 layers. Calls are synchronous and have no sender-imposed concurrency cap.

Operators can lower these caps with `HTTP_SENDER_TIMEOUT_SECONDS` (1–9), `HTTP_SENDER_MAX_REQUEST_BODY` (1–737280 bytes), and `HTTP_SENDER_MAX_RESPONSE_BODY` (1–409600 bytes). Startup rejects values outside these ranges. Runtime settings cannot raise the transport-safe defaults.

Only HTTP and HTTPS are accepted. TLS certificate verification stays enabled. The sender does not follow redirects, automatically decompress response bodies, or retry HTTP requests. Each request checks the current approval. DNS results are validated and connections dial the validated addresses, protecting against rebinding. Local, private, reserved, nonpublic, transition, and metadata destinations are blocked. Special-purpose ranges marked globally reachable by IANA remain eligible; this includes the assigned IPv4 anycast/AS112/AMT addresses and the specifically allocated IPv6 protocol anycast, AMT, AS112, ORCHIDv2, and DET ranges. Host, proxy, forwarding, and connection-management headers are rejected. Sensitive request and response data must not be logged or persisted. Address ranges follow the current IANA IPv4 and IPv6 special-purpose registries: [IPv4](https://www.iana.org/assignments/iana-ipv4-special-registry) and [IPv6](https://www.iana.org/assignments/iana-ipv6-special-registry).

## Installation and operation

Build both frontend artifacts with `npm ci && npm run build`. Vite writes the static installer interface to `dist/installer` and the installed manager interface to `web/dist`, which the Go service embeds. The root `deploy-commander.json` points the native Deploy Commander CLI at `dist/installer`; publish it with `npm run publish:installer` after configuring a local `.env` with `COMMANDER_URL`, `COMMANDER_USERNAME`, and `COMMANDER_PASSWORD`. The installer is published as a static manager interface and does not have a container image.

The installer deploys the predefined image `ezenki/deploy-commander-request-extension:latest` with the standard `ezenki/deploy-commander-runner:latest` runner. Build the full-stack image for `linux/amd64` and `linux/arm64` with `./build.sh`. Its default output is the OCI archive `dist/images/deploy-commander-request-extension.oci.tar`; the selected Buildx builder must support multi-platform builds and the OCI exporter. Select a different capable builder with `BUILDX_BUILDER=<builder-name> ./build.sh` if needed. The archive's top-level `index.json` references the image index blob under `blobs/sha256/`; inspect that index's `manifests` and confirm `linux/amd64` and `linux/arm64` before loading or distributing the archive. Set `PUBLISH=1 ./build.sh` only when ready to push the single multi-platform image index. Registry publication is separate from static installer publication.

Open the installer inside Deploy Commander and approve the Commander Connection Block request to register kind `sender`. The installer uses the predefined backend image and the Manager SDK helper's standard `ezenki/deploy-commander-runner:latest` selection. The standard runner image resolved to `sha256:4ef7e3cef35c0ad725b9a77c55d555e7eeedddf713025b3add7e210882ed7077` when pulled on 2026-12-12; the helper's tag remains mutable. It sends `values_version: 1` so the runner resolves the Commander password and signing key from existing connection secrets. The backend uses the manager's assigned database for registrations and replay claims. The runner health check must pass before redirecting the manager interface. Full teardown uses the runner's main-queue `teardown` action.

Operators use the installed interface to filter registrations by manager, domain, and status, then approve, deny, revoke, or reconsider a request. API routes require a sender-scoped manager token, a nonempty human `subject`, and the exact role claim `admin`. Unknown or missing identity claims fail closed. The integration guide documents `role` and `subject` as optional fields but does not define the role vocabulary; verify that `admin` is the target Commander's authoritative administrator role before enabling approvals there.

## Platform checks required before production

The Manager SDK's `RPCCaller` exposes `databaseQuery(query, bindings)` against the current manager's database. The supplied interface guide documents manager scoping but does not define whether Commander restricts write queries by human role when they arrive through the embedded wire. The sender's HTTP administrator check cannot protect records written through that separate RPC. Reproduce against the target Commander with a nonoperator session by attempting a bound `UPDATE sender_domain SET status = 'approved' ...` through `caller.databaseQuery`; verify that it is denied, then repeat with an authorized operator. Do not expose approvals to callers until this role-level database authorization is confirmed or Commander adds a restricted database capability.

The standard runner removes the sender service and redirect. The installer then calls the Manager Interface's owner-scoped `caller.deleteConnection(connectionId)` only after that teardown run completes, removing the Commander connection that carries the `sender` extension registration. If the browser closes before cleanup, the installer shows a retryable **Disconnect extension** action after it reloads the completed teardown run. The [Manager Interface guide](MANAGER_INTERFACE_GUIDE.md#delete-a-connection) documents that deletion uses the trusted current manager identity and accepts only a connection ID. Verify against the target Commander that `getExtensions({kind:"sender"})` no longer returns the registration after deletion, and record the Commander version, published runner digest, and caller/operator/nonoperator test results before production use.
