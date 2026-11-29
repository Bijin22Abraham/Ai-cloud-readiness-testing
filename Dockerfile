FROM golang:1-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
RUN CGO_ENABLED=0 go build -mod=readonly -trimpath -o /out/mock-service ./cmd/mock-service && \
    CGO_ENABLED=0 go build -mod=readonly -trimpath -o /out/readiness-checker ./cmd/readiness-checker

FROM alpine:3.22
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/mock-service /usr/local/bin/mock-service
COPY --from=build /out/readiness-checker /usr/local/bin/readiness-checker
WORKDIR /app
COPY config.docker.yaml /app/config.docker.yaml
RUN mkdir -p /app/reports && chown 65532:65532 /app/reports
USER 65532:65532
EXPOSE 8080
CMD ["mock-service", "-addr", ":8080"]
