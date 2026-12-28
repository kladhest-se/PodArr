FROM golang:1.27.5 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY internal/ ./internal/
COPY *.go index.html *.js app.css arr-ui.css ./
RUN CGO_ENABLED=0 go build -trimpath -o /podarr .

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /podarr /podarr
USER 1000:1000
ENV PODARR_ADDR=:8787 PODARR_DATA=/data PODARR_MEDIA=/media
EXPOSE 8787
ENV ARR_DOCKER=1
ENTRYPOINT ["/podarr"]
