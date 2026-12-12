FROM node:22-alpine AS installer-build
WORKDIR /src
ARG SENDER_IMAGE=ezenki/http-sender-manager:latest
ENV VITE_SENDER_IMAGE=$SENDER_IMAGE
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN npm run build

FROM scratch
COPY --from=installer-build /src/dist /dist
