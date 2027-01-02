/* ipp-usb - HTTP reverse proxy, backed by IPP-over-USB connection to device
 *
 * Copyright (C) 2026 and up by Susmita Bhattacharya (sb2318@it.jgec.ac.in)
 * See LICENSE for license terms and conditions
 *
 * Tests for eSCL service registration and ScannerCapabilities decoding
 */

package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

// TestEsclCapsDecoder verifies decoding of eSCL ScannerCapabilities XML
// across Platen, ADF, Duplex, and malformed/invalid-UTF-8 inputs.
func TestEsclCapsDecoder(t *testing.T) {
	tests := []struct {
		name         string
		xml          string
		wantErr      bool
		wantVersion  string
		wantPlaten   bool
		wantADF      bool
		wantDuplex   bool
		wantUUID     string
		wantAdminURL string
		wantRepr     string
		wantCS       []string
		wantPDL      []string
	}{
		{
			name: "full-featured MFP with Platen, ADF, and Duplex",
			xml: `<?xml version="1.0" encoding="UTF-8"?>
<scan:ScannerCapabilities xmlns:scan="http://schemas.hp.com/imaging/escl/2011/05/03" xmlns:pwg="http://www.pwg.org/schemas/2010/12/sm">
  <pwg:Version>2.6</pwg:Version>
  <scan:UUID>12345678-1234-1234-1234-1234567890ab</scan:UUID>
  <scan:AdminURI>http://localhost/admin</scan:AdminURI>
  <scan:IconURI>http://localhost/icon.png</scan:IconURI>
  <scan:Platen>
    <scan:PlatenInputCaps>
      <scan:SettingProfiles>
        <scan:SettingProfile>
          <scan:ColorModes>
            <scan:ColorMode>RGB24</scan:ColorMode>
            <scan:ColorMode>Grayscale8</scan:ColorMode>
            <scan:ColorMode>BlackAndWhite1</scan:ColorMode>
          </scan:ColorModes>
          <scan:DocumentFormats>
            <pwg:DocumentFormat>application/pdf</pwg:DocumentFormat>
            <pwg:DocumentFormat>image/jpeg</pwg:DocumentFormat>
            <scan:DocumentFormatExt>image/tiff</scan:DocumentFormatExt>
          </scan:DocumentFormats>
        </scan:SettingProfile>
      </scan:SettingProfiles>
    </scan:PlatenInputCaps>
  </scan:Platen>
  <scan:Adf>
    <scan:AdfDuplexInputCaps/>
  </scan:Adf>
</scan:ScannerCapabilities>`,
			wantVersion:  "2.6",
			wantPlaten:   true,
			wantADF:      true,
			wantDuplex:   true,
			wantUUID:     "12345678-1234-1234-1234-1234567890ab",
			wantAdminURL: "http://localhost/admin",
			wantRepr:     "http://localhost/icon.png",
			wantCS:       []string{"color", "grayscale", "binary"},
			wantPDL:      []string{"application/pdf", "image/jpeg", "image/tiff"},
		},
		{
			name: "platen-only scanner without ADF or Duplex",
			xml: `<?xml version="1.0" encoding="UTF-8"?>
<scan:ScannerCapabilities xmlns:scan="http://schemas.hp.com/imaging/escl/2011/05/03" xmlns:pwg="http://www.pwg.org/schemas/2010/12/sm">
  <pwg:Version>2.5</pwg:Version>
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
</scan:ScannerCapabilities>`,
			wantVersion: "2.5",
			wantPlaten:  true,
			wantADF:     false,
			wantDuplex:  false,
			wantCS:      []string{"color"},
			wantPDL:     []string{"image/jpeg"},
		},
		{
			name: "ADF-only scanner with Duplex",
			xml: `<?xml version="1.0" encoding="UTF-8"?>
<scan:ScannerCapabilities xmlns:scan="http://schemas.hp.com/imaging/escl/2011/05/03" xmlns:pwg="http://www.pwg.org/schemas/2010/12/sm">
  <pwg:Version>2.0</pwg:Version>
  <scan:Adf>
    <scan:AdfSimplexInputCaps>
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
    </scan:AdfSimplexInputCaps>
    <scan:AdfDuplexInputCaps/>
  </scan:Adf>
</scan:ScannerCapabilities>`,
			wantVersion: "2.0",
			wantPlaten:  false,
			wantADF:     true,
			wantDuplex:  true,
			wantCS:      []string{"grayscale"},
			wantPDL:     []string{"application/pdf"},
		},
		{
			name:    "malformed XML",
			xml:     `<scan:ScannerCapabilities><pwg:Version>2.0</scan:ScannerCapabilities>`,
			wantErr: true,
		},
		{
			name:    "invalid UTF-8 in XML",
			xml:     "<?xml version=\"1.0\"?><scan:ScannerCapabilities><pwg:Version>\xff\xfe</pwg:Version></scan:ScannerCapabilities>",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dec := newEsclCapsDecoder(nil)
			err := dec.decode(bytes.NewBufferString(tt.xml))
			if (err != nil) != tt.wantErr {
				t.Fatalf("decode() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}

			if dec.version != tt.wantVersion {
				t.Errorf("version = %q, want %q", dec.version, tt.wantVersion)
			}
			if dec.platen != tt.wantPlaten {
				t.Errorf("platen = %v, want %v", dec.platen, tt.wantPlaten)
			}
			if dec.adf != tt.wantADF {
				t.Errorf("adf = %v, want %v", dec.adf, tt.wantADF)
			}
			if dec.duplex != tt.wantDuplex {
				t.Errorf("duplex = %v, want %v", dec.duplex, tt.wantDuplex)
			}
			if dec.uuid != tt.wantUUID {
				t.Errorf("uuid = %q, want %q", dec.uuid, tt.wantUUID)
			}
			if dec.adminurl != tt.wantAdminURL {
				t.Errorf("adminurl = %q, want %q", dec.adminurl, tt.wantAdminURL)
			}
			if dec.representation != tt.wantRepr {
				t.Errorf("representation = %q, want %q", dec.representation, tt.wantRepr)
			}
			if len(dec.cs) != len(tt.wantCS) {
				t.Errorf("got %d color modes (%v), want %d (%v)",
					len(dec.cs), dec.cs, len(tt.wantCS), tt.wantCS)
			}
			for _, cs := range tt.wantCS {
				if _, ok := dec.cs[cs]; !ok {
					t.Errorf("missing expected color mode %q", cs)
				}
			}
			if len(dec.pdl) != len(tt.wantPDL) {
				t.Errorf("got %d document formats (%v), want %d (%v)",
					len(dec.pdl), dec.pdl, len(tt.wantPDL), tt.wantPDL)
			}
			for _, pdl := range tt.wantPDL {
				if _, ok := dec.pdl[pdl]; !ok {
					t.Errorf("missing expected document format %q", pdl)
				}
			}
		})
	}
}

// TestEsclServiceValidationAndUUIDFallback verifies EsclService required-field
// validation and fallback to usbinfo.UUID() when pwg:UUID is omitted.
func TestEsclServiceValidationAndUUIDFallback(t *testing.T) {
	tests := []struct {
		name        string
		xml         string
		wantErrSub  string
		wantUUIDSet bool
	}{
		{
			name: "missing pwg:Version",
			xml: `<scan:ScannerCapabilities xmlns:scan="http://schemas.hp.com/imaging/escl/2011/05/03" xmlns:pwg="http://www.pwg.org/schemas/2010/12/sm">
  <scan:Platen>
    <scan:PlatenInputCaps><scan:SettingProfiles><scan:SettingProfile>
      <scan:ColorModes><scan:ColorMode>RGB24</scan:ColorMode></scan:ColorModes>
      <scan:DocumentFormats><pwg:DocumentFormat>image/jpeg</pwg:DocumentFormat></scan:DocumentFormats>
    </scan:SettingProfile></scan:SettingProfiles></scan:PlatenInputCaps>
  </scan:Platen>
</scan:ScannerCapabilities>`,
			wantErrSub: "missing pwg:Version",
		},
		{
			name: "missing scan:ColorMode",
			xml: `<scan:ScannerCapabilities xmlns:scan="http://schemas.hp.com/imaging/escl/2011/05/03" xmlns:pwg="http://www.pwg.org/schemas/2010/12/sm">
  <pwg:Version>2.0</pwg:Version>
  <scan:Platen>
    <scan:PlatenInputCaps><scan:SettingProfiles><scan:SettingProfile>
      <scan:DocumentFormats><pwg:DocumentFormat>image/jpeg</pwg:DocumentFormat></scan:DocumentFormats>
    </scan:SettingProfile></scan:SettingProfiles></scan:PlatenInputCaps>
  </scan:Platen>
</scan:ScannerCapabilities>`,
			wantErrSub: "missing scan:ColorMode",
		},
		{
			name: "missing pwg:DocumentFormat",
			xml: `<scan:ScannerCapabilities xmlns:scan="http://schemas.hp.com/imaging/escl/2011/05/03" xmlns:pwg="http://www.pwg.org/schemas/2010/12/sm">
  <pwg:Version>2.0</pwg:Version>
  <scan:Platen>
    <scan:PlatenInputCaps><scan:SettingProfiles><scan:SettingProfile>
      <scan:ColorModes><scan:ColorMode>RGB24</scan:ColorMode></scan:ColorModes>
    </scan:SettingProfile></scan:SettingProfiles></scan:PlatenInputCaps>
  </scan:Platen>
</scan:ScannerCapabilities>`,
			wantErrSub: "missing pwg:DocumentFormat",
		},
		{
			name: "neither Platen nor ADF",
			xml: `<scan:ScannerCapabilities xmlns:scan="http://schemas.hp.com/imaging/escl/2011/05/03" xmlns:pwg="http://www.pwg.org/schemas/2010/12/sm">
  <pwg:Version>2.0</pwg:Version>
  <scan:ColorModes><scan:ColorMode>RGB24</scan:ColorMode></scan:ColorModes>
  <scan:DocumentFormats><pwg:DocumentFormat>image/jpeg</pwg:DocumentFormat></scan:DocumentFormats>
</scan:ScannerCapabilities>`,
			wantErrSub: "missing scan:ColorMode",
		},
		{
			name: "missing pwg:UUID falls back to usbinfo.UUID()",
			xml: `<scan:ScannerCapabilities xmlns:scan="http://schemas.hp.com/imaging/escl/2011/05/03" xmlns:pwg="http://www.pwg.org/schemas/2010/12/sm">
  <pwg:Version>2.0</pwg:Version>
  <scan:Platen>
    <scan:PlatenInputCaps><scan:SettingProfiles><scan:SettingProfile>
      <scan:ColorModes><scan:ColorMode>RGB24</scan:ColorMode></scan:ColorModes>
      <scan:DocumentFormats><pwg:DocumentFormat>image/jpeg</pwg:DocumentFormat></scan:DocumentFormats>
    </scan:SettingProfile></scan:SettingProfiles></scan:PlatenInputCaps>
  </scan:Platen>
</scan:ScannerCapabilities>`,
			wantUUIDSet: true,
		},
	}

	usbinfo := UsbDeviceInfo{
		Vendor:       0x03f0,
		Product:      0x1234,
		SerialNumber: "CN123456",
		Manufacturer: "HP",
		ProductName:  "LaserJet MFP",
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/eSCL/ScannerCapabilities" {
					http.NotFound(w, r)
					return
				}
				w.Header().Set("Content-Type", "text/xml")
				_, _ = w.Write([]byte(tt.xml))
			}))
			defer srv.Close()

			u, err := url.Parse(srv.URL)
			if err != nil {
				t.Fatalf("url.Parse: %v", err)
			}
			port, err := strconv.Atoi(u.Port())
			if err != nil {
				t.Fatalf("strconv.Atoi: %v", err)
			}

			var services DNSSdServices
			_, err = EsclService(NewLogger().ToNowhere().Begin(), &services, port, usbinfo, nil, srv.Client())
			if tt.wantErrSub != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErrSub) {
					t.Fatalf("EsclService() error = %v, want substring %q", err, tt.wantErrSub)
				}
				return
			}
			if err != nil {
				t.Fatalf("EsclService() unexpected error: %v", err)
			}
			if tt.wantUUIDSet {
				if len(services) != 1 {
					t.Fatalf("got %d services, want 1", len(services))
				}
				svc := services[0]
				if svc.Type != "_uscan._tcp" {
					t.Errorf("service type = %q, want %q", svc.Type, "_uscan._tcp")
				}
				txt := make(map[string]string, len(svc.Txt))
				for _, item := range svc.Txt {
					txt[item.Key] = item.Value
				}
				wantTxt := map[string]string{
					"duplex":  "F",
					"is":      "platen",
					"cs":      "color",
					"pdl":     "image/jpeg",
					"UUID":    usbinfo.UUID(),
					"ty":      usbinfo.ProductName,
					"rs":      "eSCL",
					"vers":    "2.0",
					"txtvers": "1",
				}
				for k, want := range wantTxt {
					if got := txt[k]; got != want {
						t.Errorf("TXT %s = %q, want %q", k, got, want)
					}
				}
			}
		})
	}
}

// TestEsclServiceHTTPError verifies that EsclService returns the HTTP status
// code and an error when the scanner responds with a non-2xx status.
func TestEsclServiceHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "service unavailable", http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("url.Parse: %v", err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("strconv.Atoi: %v", err)
	}

	var services DNSSdServices
	status, err := EsclService(NewLogger().ToNowhere().Begin(), &services, port, UsbDeviceInfo{}, nil, srv.Client())
	if err == nil {
		t.Fatal("expected error for 503 response, got nil")
	}
	if status != http.StatusServiceUnavailable {
		t.Errorf("httpstatus = %d, want %d", status, http.StatusServiceUnavailable)
	}
}

// TestEsclUUIDPrecedence verifies that an IPP-provided UUID takes precedence
// over scan:UUID in the eSCL XML response, and that scan:UUID is normalized
// when no IPP UUID is supplied.
func TestEsclUUIDPrecedence(t *testing.T) {
	xmlData := `<scan:ScannerCapabilities>
  <scan:UUID>urn:uuid:12345678-1234-1234-1234-1234567890AB</scan:UUID>
  <pwg:Version>2.0</pwg:Version>
</scan:ScannerCapabilities>`

	decNoIPP := newEsclCapsDecoder(nil)
	if err := decNoIPP.decode(bytes.NewBufferString(xmlData)); err != nil {
		t.Fatalf("decode() error = %v", err)
	}
	if want := "12345678-1234-1234-1234-1234567890ab"; decNoIPP.uuid != want {
		t.Errorf("uuid without ippinfo = %q, want %q", decNoIPP.uuid, want)
	}

	ippinfo := &IppPrinterInfo{
		UUID: "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
	}
	decWithIPP := newEsclCapsDecoder(ippinfo)
	if err := decWithIPP.decode(bytes.NewBufferString(xmlData)); err != nil {
		t.Fatalf("decode() error = %v", err)
	}
	if decWithIPP.uuid != ippinfo.UUID {
		t.Errorf("uuid with ippinfo = %q, want %q", decWithIPP.uuid, ippinfo.UUID)
	}
}
