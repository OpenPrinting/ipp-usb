# goipp

[![Go Reference](https://pkg.go.dev/badge/https:/github.com)](https://pkg.go.dev/github.com/OpenPrinting/goipp)
![GitHub](https://img.shields.io/github/license/OpenPrinting/goipp)
[![Coverage Status](https://coveralls.io/repos/github/OpenPrinting/goipp/badge.svg?branch=master)](https://coveralls.io/github/OpenPrinting/goipp?branch=master)

The goipp library is a fairly complete implementation of the IPP core protocol
[RFC 8010](https://www.rfc-editor.org/info/rfc8010/) in pure Go. Essentially,
it is an IPP message parser/composer. Transport is not implemented here,
because the Go standard library has an excellent built-in HTTP client and
server, and it doesn't make a lot of sense to duplicate that here.

High-level requests, like "print a file", are also not implemented, only the
low-level stuff.

The library has been used in production for years in
[ipp-usb](https://github.com/OpenPrinting/ipp-usb) and several third-party
projects. It follows strict backward-compatibility guarantees similar to the Go
standard library — existing public APIs will not be broken.

All documentation is on [pkg.go.dev](https://pkg.go.dev/github.com/OpenPrinting/goipp).
Pull requests are welcome, assuming they don't break the existing API.
