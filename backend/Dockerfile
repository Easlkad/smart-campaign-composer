FROM golang:1.27 AS source
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .

FROM source AS test
# The build cache is kept between runs. -count=1 still runs every test.
CMD ["sh", "-c", "go vet ./... && go test -race -count=1 ./..."]

FROM golang:1.27 AS staticcheck
RUN go install honnef.co/go/tools/cmd/staticcheck@v0.8.2

FROM source AS static
COPY --from=staticcheck /go/bin/staticcheck /usr/local/bin/staticcheck
CMD ["staticcheck", "./..."]

FROM golang:1.27 AS govulncheck
RUN go install golang.org/x/vuln/cmd/govulncheck@v1.11.0

FROM source AS vulnerabilities
COPY --from=govulncheck /go/bin/govulncheck /usr/local/bin/govulncheck
CMD ["govulncheck", "./..."]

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

FROM runtime AS delete-customer
COPY --from=build /out/delete-customer /usr/local/bin/delete-customer
ENTRYPOINT ["delete-customer"]

FROM runtime AS user
COPY --from=build /out/user /usr/local/bin/user
ENTRYPOINT ["user"]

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
