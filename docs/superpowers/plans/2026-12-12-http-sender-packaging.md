# HTTP Sender Packaging Correction

> Implement in Luna using `superpowers:executing-plans` and jCodeMunch. Start a managed worktree from `main` and report its merge status at handoff.

**Goal** — Publish the installer through the native Commander frontend CLI and build one full stack image, `ezenki/deploy-commander-request-extension:latest`, for `linux/amd64` and `linux/arm64`.

The packaging request supersedes the installer image and image name in the [original plan](2026-12-12-http-sender.md). Use the [Manager Interface Guide](../../integrations/MANAGER_INTERFACE_GUIDE.md#publishing-a-built-manager-interface) for static publication. The existing local handoff and deferred live Commander checks still apply.

## Task 1: Separate the installer from the full stack artifact

- [x] Add exact image assertions to the recording SDK wire test in `shared/deployment-actions.test.ts` for setup and update. Verify that the old reference fails the assertions. Keep the existing teardown assertion.
- [x] Set `BACKEND_IMAGE` to `ezenki/deploy-commander-request-extension:latest` in `shared/deployment.ts`. Remove the `backendImage` override and the `VITE_SENDER_IMAGE` plumbing from shared deployment code, Vite declarations, and the Dockerfile. Update deployment tests for the fixed image.
- [x] Give Vite separate build commands in `package.json` and `vite.config.ts`. Build the installer `index.html` into `dist/installer` and the installed manager `manager.html` into `web/dist` for Go embedding. Make `npm run build` run both commands and point `deploy-commander.json` at `dist/installer`. Remove the asset copy script if the direct manager build makes it unused. Delete `installer/Dockerfile`.
- [x] Run the frontend tests and type check, build both entry points, and verify each output includes only its own HTML entry with resolvable relative asset references. Run the existing Go tests after building the manager assets.

## Task 2: Build one image for both architectures

- [x] Update the root `Dockerfile` to build only the installed manager frontend and Go service. Run the Node and Go build stages on `$BUILDPLATFORM`. Use `TARGETOS` and `TARGETARCH` to cross compile the Go binary with `CGO_ENABLED=0`. Keep the distroless nonroot runtime.
- [x] Make `build.sh` a Bash script that runs Docker Buildx for `linux/amd64,linux/arm64`, tagging the result `ezenki/deploy-commander-request-extension:latest`. Use the selected Buildx builder. With `PUBLISH=1`, push a single image index. By default, export both platforms to `dist/images/deploy-commander-request-extension.oci.tar` using the OCI exporter. Explain the required OCI-capable builder and the opt-in push in the README and integration guide. Keep installer publication documented as a separate `npm run publish:installer` command.
- [x] Run `bash -n build.sh` and build the local OCI archive with a builder that supports the OCI exporter. Inspect the archive index and confirm runnable manifests for both architectures. Record the results. Keep registry publication and live Commander smoke testing deferred.
