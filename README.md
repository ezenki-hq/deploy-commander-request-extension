# HTTP Sender Manager

Deploy Commander extension manager for requesting exact hostname approvals and sending synchronous HTTP and HTTPS requests.

To use HTTP Sender from another manager, see the [integration guide](HTTP_SENDER_MANAGER.md).

Run `npm ci && npm test && npm run check && npm run build` and `go test -race ./...` for local verification. The build writes the installer interface to `dist/installer` and the installed manager assets to `web/dist`. To publish the static installer, set `COMMANDER_URL`, `COMMANDER_USERNAME`, and `COMMANDER_PASSWORD` in a local `.env`, then run `npm run build:installer && npm run publish:installer`.

Run `./build.sh` to build the single full-stack image `ezenki/deploy-commander-request-extension:latest` for `linux/amd64` and `linux/arm64`. By default, Buildx exports both platforms to `dist/images/deploy-commander-request-extension.oci.tar`; the selected builder must support the OCI exporter. If needed, select a capable builder with `BUILDX_BUILDER=<builder-name> ./build.sh`. Set `PUBLISH=1 ./build.sh` to push one multi-platform image index to the registry. Installer publication remains a separate native CLI operation.

The backend requires `MANAGER_ID`, `COMMANDER_API`, `COMMANDER_PASSWORD`, and `COMMANDER_EXTENSION_SIGNING_KEY`. Configure these through Commander manager and connection secrets. Never commit secret values.
