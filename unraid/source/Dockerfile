FROM scratch
ADD runtime.tar /
ENV PATH=/usr/local/bin:/usr/bin:/bin:/opt/pair/bin
ENV HOME=/data/home
ENV XDG_CONFIG_HOME=/data/config
ENV XDG_CACHE_HOME=/data/cache
ENV XDG_DATA_HOME=/data/local-share
ENV PAIR_STATE_DIR=/data
ENV PAIR_TASKS=1 PAIR_UNIFIED=1 PAIR_BUFFER_CHAT=1
ENV PAIR_UI_DIR=/opt/pair/default-ui
ENV PAIR_BIN_DIR=/opt/pair/bin
ENV PAIR_GATEWAY_BIND=0.0.0.0:17840
ENV PAIR_ALLOWED_CIDRS=127.0.0.0/8,192.168.0.0/16,10.0.0.0/8,172.16.0.0/12
ENV PAIR_CONTROL_SOCKET=/tmp/pair-core/control.sock
USER 17840:100
WORKDIR /opt/pair/bin
EXPOSE 17840/tcp
STOPSIGNAL SIGTERM
HEALTHCHECK --interval=30s --timeout=5s --start-period=30s --retries=3 CMD ["/usr/local/bin/pairctl","ready"]
ENTRYPOINT ["/opt/pair/bin/pair-core"]
