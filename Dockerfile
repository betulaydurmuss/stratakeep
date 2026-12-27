FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod *.go ./
COPY cmd ./cmd
COPY internal ./internal
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/stratakeep ./cmd/stratakeep

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/stratakeep /usr/local/bin/stratakeep
USER nonroot:nonroot
EXPOSE 8778
ENTRYPOINT ["/usr/local/bin/stratakeep"]
# The panel needs a token here: -e STRATAKEEP_TOKEN=...
CMD ["serve", "-addr", "0.0.0.0:8778", "-listen-any"]
