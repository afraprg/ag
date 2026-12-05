# Build stage
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/ag .

# Runtime stage: ag runs commands with bash, so the image needs a shell.
FROM alpine:3.23
RUN apk add --no-cache bash git
COPY --from=build /out/ag /usr/local/bin/ag
WORKDIR /root
ENTRYPOINT ["ag"]
