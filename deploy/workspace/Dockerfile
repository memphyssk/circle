FROM alpine:3.23
RUN apk add --no-cache ca-certificates su-exec
COPY circle-workspace /usr/local/bin/circle-workspace
COPY start.sh /start.sh
ENTRYPOINT ["/bin/sh","/start.sh"]
