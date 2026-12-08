FROM scratch
COPY --chmod=0555 arrow-engine /arrow-engine
COPY --chmod=0444 templates.yaml /config/templates.yaml
WORKDIR /data
ENTRYPOINT ["/arrow-engine"]
