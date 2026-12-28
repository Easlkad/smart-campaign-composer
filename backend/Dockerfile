FROM golang:1.27 AS source
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .

FROM source AS test
CMD ["sh", "-c", "go vet ./... && go test -race ./..."]

FROM source AS build
RUN CGO_ENABLED=0 go build -o /out/ ./cmd/...

FROM alpine:3.23 AS api
COPY --from=build /out/api /usr/local/bin/api
USER nobody
ENTRYPOINT ["api"]
