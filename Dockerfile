FROM alpine:3.24

# Install necessary packages
RUN apk --no-cache add ca-certificates tzdata \
 && addgroup -S libredesk \
 && adduser -S -G libredesk -h /libredesk libredesk

# Set the working directory to /libredesk
WORKDIR /libredesk

# Copy necessary files
COPY --chown=libredesk:libredesk libredesk .
COPY --chown=libredesk:libredesk config.sample.toml config.toml
COPY --chown=libredesk:libredesk LICENSE NOTICE .

# The default config writes uploads here; it must exist and be writable by the
# unprivileged runtime user.
RUN mkdir -p uploads && chown libredesk:libredesk uploads

# Expose port 9000 for the application
EXPOSE 9000

HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
  CMD wget -qO- http://127.0.0.1:9000/health >/dev/null 2>&1 || exit 1

USER libredesk

# Set the default command to run the libredesk binary
CMD ["./libredesk"]
