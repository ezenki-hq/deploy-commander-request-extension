FROM node:22-alpine AS web-build
WORKDIR /src
ARG SENDER_IMAGE=ezenki/http-sender-manager:latest
ENV VITE_SENDER_IMAGE=$SENDER_IMAGE
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN npm run check && npm run build

FROM golang:1.23-alpine AS backend-build
WORKDIR /src
ARG SENDER_IMAGE=ezenki/http-sender-manager:latest
ENV VITE_SENDER_IMAGE=$SENDER_IMAGE
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web-build /src/dist ./web/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/http-sender ./cmd/http-sender

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=backend-build --chown=nonroot:nonroot /out/http-sender /http-sender
EXPOSE 8080
ENTRYPOINT ["/http-sender"]
