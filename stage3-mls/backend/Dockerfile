FROM golang:1.26.4 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /devserver ./cmd/devserver

FROM scratch
COPY --from=build /devserver /devserver
USER 65534
EXPOSE 8084
ENTRYPOINT ["/devserver"]
