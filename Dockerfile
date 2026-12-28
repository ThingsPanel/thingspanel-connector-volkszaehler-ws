FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/app .
FROM alpine:3.20
RUN apk add --no-cache ca-certificates && test "$(id -u nobody)" = 65534 && test "$(id -g nobody)" = 65534
COPY --from=build /out/app /app
COPY licenses /licenses
COPY --from=build /usr/local/go/LICENSE /licenses/go-stdlib-LICENSE.txt
COPY --from=build /usr/local/go/PATENTS /licenses/go-stdlib-PATENTS.txt
COPY LICENSE LICENSE_SCOPE.md NOTICE /licenses/first-party/
USER 65534:65534
EXPOSE 9001
ENTRYPOINT ["/app"]
