FROM golang:1.27 AS source
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .

FROM source AS test
CMD ["sh", "-c", "go vet ./... && go test -race ./..."]

FROM source AS build
RUN CGO_ENABLED=0 go build -o /out/ ./cmd/...

FROM alpine:3.23 AS runtime
USER nobody

FROM runtime AS migrate
COPY --from=build /out/migrate /usr/local/bin/migrate
ENTRYPOINT ["migrate"]

FROM runtime AS seed
COPY --from=build /out/seed /usr/local/bin/seed
ENTRYPOINT ["seed"]

FROM runtime AS eval
COPY --from=build /out/eval /usr/local/bin/eval
ENTRYPOINT ["eval"]

FROM runtime AS worker
COPY --from=build /out/worker /usr/local/bin/worker
ENTRYPOINT ["worker"]

FROM runtime AS mock-provider
COPY --from=build /out/mock-provider /usr/local/bin/mock-provider
ENTRYPOINT ["mock-provider"]

FROM runtime AS api
COPY --from=build /out/api /usr/local/bin/api
ENTRYPOINT ["api"]
