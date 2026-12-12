#!/usr/bin/env sh
set -eu

VERSION=${VERSION:-latest}
BACKEND_IMAGE=${BACKEND_IMAGE:-ezenki/http-sender-manager}
INSTALLER_IMAGE=${INSTALLER_IMAGE:-ezenki/http-sender-installer}

docker build -f Dockerfile --build-arg "SENDER_IMAGE=$BACKEND_IMAGE:$VERSION" -t "$BACKEND_IMAGE:$VERSION" .
docker build -f installer/Dockerfile --build-arg "SENDER_IMAGE=$BACKEND_IMAGE:$VERSION" -t "$INSTALLER_IMAGE:$VERSION" .

if [ "${PUBLISH:-0}" = "1" ]; then
	docker push "$BACKEND_IMAGE:$VERSION"
	docker push "$INSTALLER_IMAGE:$VERSION"
fi
