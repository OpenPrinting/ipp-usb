# Cloud-native multi-stage OCI container image for ipp-usb.
# Supports linux/amd64, linux/arm64, linux/arm/v7 (armhf), and linux/riscv64.

FROM ubuntu:24.04 AS builder

ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        gcc \
        libc6-dev \
        pkg-config \
        golang-go \
        libusb-1.0-0-dev \
        libavahi-client-dev \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /build
COPY . .

RUN go build -ldflags "-s -w" -tags nethttpomithttp2 -mod=vendor -o /build/ipp-usb . \
    && install -D -m 0755 /build/ipp-usb /build/rootfs/usr/sbin/ipp-usb \
    && install -D -m 0644 /build/ipp-usb.conf /build/rootfs/etc/ipp-usb/ipp-usb.conf \
    && install -d -m 0755 /build/rootfs/usr/share/ipp-usb/quirks \
    && install -m 0644 /build/ipp-usb-quirks/* /build/rootfs/usr/share/ipp-usb/quirks/ \
    && install -D -m 0644 /build/LICENSE /build/rootfs/usr/share/licenses/ipp-usb/LICENSE

FROM ubuntu:24.04

LABEL org.opencontainers.image.title="ipp-usb" \
      org.opencontainers.image.description="HTTP reverse proxy, backed by IPP-over-USB connection to device" \
      org.opencontainers.image.source="https://github.com/OpenPrinting/ipp-usb" \
      org.opencontainers.image.licenses="BSD-2-Clause"

ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        libusb-1.0-0 \
        libavahi-client3 \
    && rm -rf /var/lib/apt/lists/*

COPY --from=builder /build/rootfs/ /

RUN install -d -m 0755 \
        /etc/ipp-usb/quirks \
        /var/ipp-usb/lock \
        /var/ipp-usb/dev \
        /var/log/ipp-usb

VOLUME ["/etc/ipp-usb", "/var/ipp-usb", "/var/log/ipp-usb"]

ENTRYPOINT ["/usr/sbin/ipp-usb"]
CMD ["standalone", "-console"]
