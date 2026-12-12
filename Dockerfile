FROM --platform=$BUILDPLATFORM node:22-alpine AS web-build
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN npm run build:manager

FROM --platform=$BUILDPLATFORM golang:1.23-alpine AS backend-build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web-build /src/web/dist ./web/dist
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/http-sender ./cmd/http-sender

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=backend-build --chown=nonroot:nonroot /out/http-sender /http-sender
EXPOSE 8080
ENTRYPOINT ["/http-sender"]
