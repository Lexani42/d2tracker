# Build the server with the dashboard assets embedded.
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY *.go ./
COPY static ./static
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /d2tracker .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /d2tracker /d2tracker
EXPOSE 8080
USER nonroot
ENTRYPOINT ["/d2tracker"]