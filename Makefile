MANDIR      = /usr/share/man/
QUIRKSDIR   = /usr/share/ipp-usb/quirks
MANPAGES    = ipp-usb.8 ipp-usb-api.7

.DELETE_ON_ERROR:

# Merge DESTDIR and PREFIX
PREFIX := $(abspath $(DESTDIR)/$(PREFIX))
ifeq ($(PREFIX),/)
        PREFIX :=
endif

all:
	-ctags -R
	go build -ldflags "-s -w" -tags nethttpomithttp2 -mod=vendor

man:	$(MANPAGES)

%.8: %.8.scdoc
	SOURCE_DATE_EPOCH=`date -r $< +%s` scdoc < $< > $@

%.7: %.7.scdoc
	SOURCE_DATE_EPOCH=`date -r $< +%s` scdoc < $< > $@

install: all
	install -s -D -t $(PREFIX)/sbin ipp-usb
	install -m 644 -D -t $(PREFIX)/lib/udev/rules.d systemd-udev/*.rules
	install -m 644 -D -t $(PREFIX)/lib/systemd/system systemd-udev/*.service
	install -m 644 -D -t $(PREFIX)/lib/systemd/system systemd-udev/*.socket
	install -m 644 -D -t $(PREFIX)/etc/ipp-usb ipp-usb.conf
	mkdir -p $(PREFIX)/$(MANDIR)/man8
	gzip <$(MANPAGE) > $(PREFIX)$(MANDIR)/man8/$(MANPAGE).gz
	install -m 644 -D -t $(PREFIX)/$(QUIRKSDIR) ipp-usb-quirks/*

test:
	go test -mod=vendor

clean:
	rm -f ipp-usb tags
