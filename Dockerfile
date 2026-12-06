FROM golang:1.27-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/highload-rest-service .

FROM alpine:3.22

ENV TZ=Europe/Moscow

RUN addgroup -S app && adduser -S -G app app && mkdir /data && chown app:app /data
COPY --from=build /out/highload-rest-service /usr/local/bin/highload-rest-service
USER app
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/highload-rest-service"]
