# Packages a binary cross-compiled on the workstation by deploy/build.sh; the
# server is short on memory, so nothing is compiled there.
# distroless/static ships CA certificates for the market data APIs.
FROM gcr.io/distroless/static-debian12
COPY --chmod=755 stockportfolio /usr/local/bin/stockportfolio
USER 1000:1000
WORKDIR /data
ENV STOCKPORTFOLIO_LISTEN_ADDR=0.0.0.0:8080 STOCKPORTFOLIO_DB_PATH=/data/stockportfolio.db
ENTRYPOINT ["/usr/local/bin/stockportfolio"]
CMD ["serve", "-config", "/config/config.toml"]
