# HTTP Sender Manager

Deploy Commander extension manager for requesting exact hostname approvals and sending synchronous HTTP and HTTPS requests.

See [the integration guide](docs/integrations/HTTP_SENDER_MANAGER.md) for extension operations, limits, security behavior, and installation. Run `npm ci && npm test && npm run check && npm run build` and `go test -race ./...` for local verification. Publish the installer interface with `npm run publish:installer` after configuring a local `.env`. Run `./build.sh` to build the backend and installer assets images. Set `PUBLISH=1 VERSION=<tag>` to publish those images.

The backend requires `MANAGER_ID`, `COMMANDER_API`, `COMMANDER_PASSWORD`, and `COMMANDER_EXTENSION_SIGNING_KEY`. Configure these through Commander manager and connection secrets. Never commit secret values.
