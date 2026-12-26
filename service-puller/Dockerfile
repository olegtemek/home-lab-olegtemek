FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod main.go ./
RUN CGO_ENABLED=0 go build -trimpath -o /service-puller .

FROM docker:29-cli
COPY --from=build /service-puller /usr/local/bin/service-puller
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/service-puller"]
