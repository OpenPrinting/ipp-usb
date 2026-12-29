/* ipp-usb - HTTP reverse proxy, backed by IPP-over-USB connection to device
 *
 * Copyright (C) 2020 and up by Alexander Pevzner (pzz@apevzner.com)
 * See LICENSE for license terms and conditions
 *
 * Tests for escl.go
 */

package main

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

type errReadCloser struct {
	err error
}

func (e errReadCloser) Read([]byte) (int, error) { return 0, e.err }
func (e errReadCloser) Close() error             { return nil }

func txtMap(txt DNSSdTxtRecord) map[string]string {
	m := make(map[string]string, len(txt))
	for _, item := range txt {
		m[item.Key] = item.Value
	}
	return m
}

func newEsclTestClient(status int, body string) *http.Client {
	return &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: status,
				Status:     http.StatusText(status),
				Body:       io.NopCloser(strings.NewReader(body)),
				Header:     make(http.Header),
				Request:    req,
			}, nil
		}),
	}
}

func TestEsclService(t *testing.T) {
	const fullMFPXML = `<?xml version="1.0" encoding="UTF-8"?>
<scan:ScannerCapabilities xmlns:pwg="http://www.pwg.org/schemas/2010/12/sm" xmlns:scan="http://schemas.hp.com/imaging/escl/2011/05/03">
	<pwg:Version>2.63</pwg:Version>
	<scan:UUID>12345678-1234-1234-1234-1234567890ab</scan:UUID>
	<scan:AdminURI>http://printer.local/admin</scan:AdminURI>
	<scan:IconURI>http://printer.local/icon.png</scan:IconURI>
	<scan:Platen>
		<scan:PlatenInputCaps>
			<scan:SettingProfiles>
				<scan:SettingProfile>
					<scan:ColorModes>
						<scan:ColorMode>RGB24</scan:ColorMode>
						<scan:ColorMode>Grayscale8</scan:ColorMode>
					</scan:ColorModes>
					<scan:DocumentFormats>
						<pwg:DocumentFormat>image/jpeg</pwg:DocumentFormat>
						<scan:DocumentFormatExt>application/pdf</scan:DocumentFormatExt>
					</scan:DocumentFormats>
				</scan:SettingProfile>
			</scan:SettingProfiles>
		</scan:PlatenInputCaps>
	</scan:Platen>
	<scan:Adf>
		<scan:AdfSimplexInputCaps>
			<scan:SettingProfiles>
				<scan:SettingProfile>
					<scan:ColorModes>
						<scan:ColorMode>BlackAndWhite1</scan:ColorMode>
					</scan:ColorModes>
					<scan:DocumentFormats>
						<pwg:DocumentFormat>image/png</pwg:DocumentFormat>
					</scan:DocumentFormats>
				</scan:SettingProfile>
			</scan:SettingProfiles>
		</scan:AdfSimplexInputCaps>
		<scan:AdfDuplexInputCaps/>
	</scan:Adf>
</scan:ScannerCapabilities>`

	const platenOnlyXML = `<?xml version="1.0" encoding="UTF-8"?>
<scan:ScannerCapabilities>
	<pwg:Version>2.0</pwg:Version>
	<scan:Platen>
		<scan:PlatenInputCaps>
			<scan:SettingProfiles>
				<scan:SettingProfile>
					<scan:ColorModes>
						<scan:ColorMode>RGB24</scan:ColorMode>
					</scan:ColorModes>
					<scan:DocumentFormats>
						<pwg:DocumentFormat>image/jpeg</pwg:DocumentFormat>
					</scan:DocumentFormats>
				</scan:SettingProfile>
			</scan:SettingProfiles>
		</scan:PlatenInputCaps>
	</scan:Platen>
</scan:ScannerCapabilities>`

	const adfDuplexOnlyXML = `<?xml version="1.0" encoding="UTF-8"?>
<scan:ScannerCapabilities>
	<pwg:Version>2.1</pwg:Version>
	<scan:Adf>
		<scan:AdfDuplexInputCaps>
			<scan:SettingProfiles>
				<scan:SettingProfile>
					<scan:ColorModes>
						<scan:ColorMode>Grayscale8</scan:ColorMode>
					</scan:ColorModes>
					<scan:DocumentFormats>
						<pwg:DocumentFormat>application/pdf</pwg:DocumentFormat>
					</scan:DocumentFormats>
				</scan:SettingProfile>
			</scan:SettingProfiles>
		</scan:AdfDuplexInputCaps>
	</scan:Adf>
</scan:ScannerCapabilities>`

	usbinfo := UsbDeviceInfo{
		ProductName:  "Test Scanner",
		SerialNumber: "SN12345",
	}

	t.Run("full_mfp", func(t *testing.T) {
		var services DNSSdServices
		log := NewLogger().Begin()
		status, err := EsclService(log, &services, 60000, usbinfo, nil,
			newEsclTestClient(http.StatusOK, fullMFPXML))
		if err != nil {
			t.Fatalf("EsclService failed: %v", err)
		}
		if status != 0 {
			t.Fatalf("expected status 0, got %d", status)
		}
		if len(services) != 1 {
			t.Fatalf("expected 1 service, got %d", len(services))
		}

		svc := services[0]
		if svc.Type != "_uscan._tcp" || svc.Port != 60000 {
			t.Errorf("unexpected service Type/Port: %s:%d", svc.Type, svc.Port)
		}
		txt := txtMap(svc.Txt)
		for k, want := range map[string]string{
			"duplex":  "T",
			"is":      "platen,adf",
			"cs":      "binary,color,grayscale",
			"UUID":    "12345678-1234-1234-1234-1234567890ab",
			"vers":    "2.63",
			"ty":      "Test Scanner",
			"rs":      "eSCL",
			"txtvers": "1",
		} {
			if txt[k] != want {
				t.Errorf("TXT[%q] = %q, want %q", k, txt[k], want)
			}
		}
	})

	t.Run("platen_only_uuid_fallback", func(t *testing.T) {
		var services DNSSdServices
		log := NewLogger().Begin()
		_, err := EsclService(log, &services, 60000, usbinfo, nil,
			newEsclTestClient(http.StatusOK, platenOnlyXML))
		if err != nil {
			t.Fatalf("EsclService failed: %v", err)
		}
		txt := txtMap(services[0].Txt)
		if txt["duplex"] != "F" || txt["is"] != "platen" {
			t.Errorf("unexpected platen TXT: %#v", txt)
		}
		if txt["UUID"] != usbinfo.UUID() {
			t.Errorf("TXT[UUID] = %q, want fallback %q", txt["UUID"], usbinfo.UUID())
		}
	})

	t.Run("adf_duplex_only_with_ippinfo", func(t *testing.T) {
		var services DNSSdServices
		log := NewLogger().Begin()
		ippinfo := &IppPrinterInfo{
			UUID:     "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
			AdminURL: "http://ipp.local/admin",
			IconURL:  "http://ipp.local/icon.png",
		}
		_, err := EsclService(log, &services, 60000, usbinfo, ippinfo,
			newEsclTestClient(http.StatusOK, adfDuplexOnlyXML))
		if err != nil {
			t.Fatalf("EsclService failed: %v", err)
		}
		txt := txtMap(services[0].Txt)
		for k, want := range map[string]string{
			"duplex":         "T",
			"is":             "adf",
			"cs":             "grayscale",
			"UUID":           "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
			"adminurl":       "http://ipp.local/admin",
			"representation": "http://ipp.local/icon.png",
		} {
			if txt[k] != want {
				t.Errorf("TXT[%q] = %q, want %q", k, txt[k], want)
			}
		}
	})

	errorCases := []struct {
		name       string
		status     int
		body       string
		wantStatus int
		wantSubstr string
	}{
		{
			name:       "http_error",
			status:     http.StatusNotFound,
			body:       "",
			wantStatus: http.StatusNotFound,
			wantSubstr: "HTTP status:",
		},
		{
			name:   "missing_version",
			status: http.StatusOK,
			body: `<scan:ScannerCapabilities><scan:Platen><scan:PlatenInputCaps><scan:SettingProfiles><scan:SettingProfile>` +
				`<scan:ColorModes><scan:ColorMode>RGB24</scan:ColorMode></scan:ColorModes>` +
				`<scan:DocumentFormats><pwg:DocumentFormat>image/jpeg</pwg:DocumentFormat></scan:DocumentFormats>` +
				`</scan:SettingProfile></scan:SettingProfiles></scan:PlatenInputCaps></scan:Platen></scan:ScannerCapabilities>`,
			wantSubstr: "missed pwg:Version",
		},
		{
			name:   "missing_color_mode",
			status: http.StatusOK,
			body: `<scan:ScannerCapabilities><pwg:Version>2.0</pwg:Version><scan:Platen><scan:PlatenInputCaps><scan:SettingProfiles><scan:SettingProfile>` +
				`<scan:DocumentFormats><pwg:DocumentFormat>image/jpeg</pwg:DocumentFormat></scan:DocumentFormats>` +
				`</scan:SettingProfile></scan:SettingProfiles></scan:PlatenInputCaps></scan:Platen></scan:ScannerCapabilities>`,
			wantSubstr: "missed scan:ColorMode",
		},
		{
			name:   "missing_document_format",
			status: http.StatusOK,
			body: `<scan:ScannerCapabilities><pwg:Version>2.0</pwg:Version><scan:Platen><scan:PlatenInputCaps><scan:SettingProfiles><scan:SettingProfile>` +
				`<scan:ColorModes><scan:ColorMode>RGB24</scan:ColorMode></scan:ColorModes>` +
				`</scan:SettingProfile></scan:SettingProfiles></scan:PlatenInputCaps></scan:Platen></scan:ScannerCapabilities>`,
			wantSubstr: "missed pwg:DocumentFormat",
		},
		{
			name:       "missing_platen_and_adf",
			status:     http.StatusOK,
			body:       `<scan:ScannerCapabilities><pwg:Version>2.0</pwg:Version></scan:ScannerCapabilities>`,
			wantSubstr: "missed scan:ColorMode",
		},
		{
			name:       "malformed_xml",
			status:     http.StatusOK,
			body:       `<scan:ScannerCapabilities><pwg:Version>2.0</scan:ScannerCapabilities>`,
			wantSubstr: "closed by",
		},
		{
			name:       "invalid_utf8",
			status:     http.StatusOK,
			body:       "<scan:ScannerCapabilities>\xff\xfe</scan:ScannerCapabilities>",
			wantSubstr: "UTF-8",
		},
	}

	for _, tc := range errorCases {
		t.Run(tc.name, func(t *testing.T) {
			var services DNSSdServices
			log := NewLogger().Begin()
			status, err := EsclService(log, &services, 60000, usbinfo, nil,
				newEsclTestClient(tc.status, tc.body))
			if err == nil {
				t.Fatalf("expected error, got nil")
			}
			if status != tc.wantStatus {
				t.Errorf("expected status %d, got %d", tc.wantStatus, status)
			}
			if !strings.Contains(err.Error(), tc.wantSubstr) {
				t.Errorf("error %q does not contain %q", err.Error(), tc.wantSubstr)
			}
			if len(services) != 0 {
				t.Errorf("expected 0 services on error, got %d", len(services))
			}
		})
	}

	t.Run("transport_and_body_read_errors", func(t *testing.T) {
		var services DNSSdServices
		log := NewLogger().Begin()

		clientErr := &http.Client{
			Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return nil, errors.New("dial failed")
			}),
		}
		if _, err := EsclService(log, &services, 60000, usbinfo, nil, clientErr); err == nil {
			t.Fatal("expected transport error, got nil")
		}

		bodyErr := &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Body:       errReadCloser{err: errors.New("read failed")},
					Request:    req,
				}, nil
			}),
		}
		if _, err := EsclService(log, &services, 60000, usbinfo, nil, bodyErr); err == nil {
			t.Fatal("expected body read error, got nil")
		}
	})
}

func TestEsclCapsDecoderErrors(t *testing.T) {
	dec := newEsclCapsDecoder(nil)
	if err := dec.decode(bytes.NewBufferString("</scan:ScannerCapabilities>")); err == nil {
		t.Fatal("expected unexpected end element error, got nil")
	}
}
