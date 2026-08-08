FROM alpine:3.18
RUN apk add --no-cache ca-certificates tzdata
COPY disbursement-api /disbursement-api
EXPOSE 8080
ENTRYPOINT ["/disbursement-api"]
