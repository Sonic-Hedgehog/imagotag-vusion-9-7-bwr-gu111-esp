FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
RUN go test ./...
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -buildid=" -o /vap .

FROM scratch
COPY --from=build /vap /vap
USER 65532:65532
EXPOSE 8080
EXPOSE 37020/udp
ENTRYPOINT ["/vap"]
