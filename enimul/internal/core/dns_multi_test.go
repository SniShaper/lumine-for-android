package core

import (
	"errors"
	"github.com/lzpls/enimul/internal/freelru"
	"net"
	"testing"
	"time"

	"github.com/miekg/dns"
)

func stubExchange(respCode int, err error) func(*dns.Msg) (*dns.Msg, error) {
	return func(req *dns.Msg) (*dns.Msg, error) {
		if err != nil {
			return nil, err
		}
		resp := new(dns.Msg)
		resp.SetReply(req)
		resp.Rcode = respCode
		return resp, nil
	}
}

func withDNSExchanges(t *testing.T, exchanges []func(*dns.Msg) (*dns.Msg, error)) {
	t.Helper()
	origExchanges := dnsExchanges
	origSingle := dnsExchange
	origIdx := dnsExchangeIdx.Load()
	t.Cleanup(func() {
		dnsExchanges = origExchanges
		dnsExchange = origSingle
		dnsExchangeIdx.Store(origIdx)
	})
	dnsExchanges = exchanges
}

func TestExchangeMsgFallsBackToSingleExchange(t *testing.T) {
	withDNSExchanges(t, nil)
	dnsExchange = stubExchange(dns.RcodeSuccess, nil)
	if _, err := exchangeMsg(new(dns.Msg)); err != nil {
		t.Fatalf("single-exchange fallback failed: %v", err)
	}
}

func TestExchangeMsgRotatesToHealthyEndpoint(t *testing.T) {
	withDNSExchanges(t, []func(*dns.Msg) (*dns.Msg, error){
		stubExchange(0, errors.New("down")),
		stubExchange(dns.RcodeSuccess, nil),
	})
	msg := new(dns.Msg)
	msg.SetQuestion("example.com.", dns.TypeA)
	resp, err := exchangeMsg(msg)
	if err != nil {
		t.Fatalf("exchangeMsg returned error: %v", err)
	}
	if resp.Rcode != dns.RcodeSuccess {
		t.Fatalf("expected healthy endpoint response, got rcode %d", resp.Rcode)
	}
	if dnsExchangeIdx.Load() != 1 {
		t.Fatalf("sticky index not updated: got %d want 1", dnsExchangeIdx.Load())
	}
	resp, err = exchangeMsg(msg)
	if err != nil {
		t.Fatalf("second exchangeMsg returned error: %v", err)
	}
	if dnsExchangeIdx.Load() != 1 {
		t.Fatalf("sticky index moved after success: got %d", dnsExchangeIdx.Load())
	}
}

func TestHijackedDNSUsesFailover(t *testing.T) {
	withFakeIPFixtures(t)
	withDNSExchanges(t, []func(*dns.Msg) (*dns.Msg, error){stubExchange(0, errors.New("down")), stubExchange(dns.RcodeSuccess, nil)})
	dnsExchangeIdx.Store(0)
	msg := new(dns.Msg)
	msg.SetQuestion("plain.example.", dns.TypeA)
	if _, err := handleDNSQuery(msg); err != nil {
		t.Fatalf("DNS fallback: %v", err)
	}
	if dnsExchangeIdx.Load() != 1 {
		t.Fatal("backup was not used")
	}
}

func TestDNSCacheIsolatesModes(t *testing.T) {
	oldCache, oldGroup := dnsCache, dnsResolveGroup
	t.Cleanup(func() { dnsCache = oldCache; dnsResolveGroup = oldGroup })
	cache, err := freelru.NewSharded[string, string](16, hashStringXXHASH)
	if err != nil {
		t.Fatal(err)
	}
	dnsCache = cache
	dnsResolveGroup = nil
	withDNSExchanges(t, []func(*dns.Msg) (*dns.Msg, error){func(req *dns.Msg) (*dns.Msg, error) {
		r := new(dns.Msg)
		r.SetReply(req)
		switch req.Question[0].Qtype {
		case dns.TypeA:
			r.Answer = []dns.RR{&dns.A{Hdr: dns.RR_Header{Name: req.Question[0].Name, Rrtype: dns.TypeA, Class: dns.ClassINET}, A: net.ParseIP("192.0.2.1")}}
		case dns.TypeAAAA:
			r.Answer = []dns.RR{&dns.AAAA{Hdr: dns.RR_Header{Name: req.Question[0].Name, Rrtype: dns.TypeAAAA, Class: dns.ClassINET}, AAAA: net.ParseIP("2001:db8::1")}}
		}
		return r, nil
	}})
	dnsExchangeIdx.Store(0)
	for _, tc := range []struct {
		mode DNSMode
		want string
	}{{DNSModeIPv4Only, "192.0.2.1"}, {DNSModeIPv6Only, "2001:db8::1"}} {
		got, _, err := dnsResolve("example.test", tc.mode, time.Minute)
		if err != nil || got != tc.want {
			t.Fatalf("mode %v: %s %v", tc.mode, got, err)
		}
	}
}
