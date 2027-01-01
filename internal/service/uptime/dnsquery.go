package uptime

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	"github.com/DarknessKiller/pingopher/internal/model"
)

const (
	dnsQueryTimeout = 2 * time.Second
	maxCNAMELinks   = 8
	maxDNSTTL       = math.MaxUint32 * time.Second
)

type dnsRecord struct {
	IP  net.IP
	TTL time.Duration
}

type dnsAlias struct {
	Name  string
	TTL   time.Duration
	Links int
}

// resolveFunc performs one uncached lookup for host.
type resolveFunc func(ctx context.Context, host string) ([]dnsRecord, error)

// resolveFuncFor reads the nameserver list lazily, so it is only touched on a cache miss.
func resolveFuncFor(dns model.DNS) resolveFunc {
	return func(ctx context.Context, host string) ([]dnsRecord, error) {
		servers, network := nameServersFor(dns)
		return resolveHost(ctx, servers, network, host)
	}
}

// System DNS reads /etc/resolv.conf; a custom entry targets its own configured address.
func nameServersFor(dns model.DNS) ([]string, string) {
	network := strings.ToLower(dns.Protocol)
	if network != "tcp" {
		network = "udp"
	}

	if dns.IP == "" || dns.Name == "System DNS" {
		return systemNameServers(), network
	}

	port := "53"
	if dns.Port != 0 {
		port = strconv.Itoa(int(dns.Port))
	}
	return []string{net.JoinHostPort(dns.IP, port)}, network
}

func systemNameServers() []string {
	data, err := os.ReadFile("/etc/resolv.conf")
	if err != nil {
		return nil
	}

	var servers []string
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "nameserver" {
			continue
		}
		servers = append(servers, net.JoinHostPort(fields[1], "53"))
	}
	return servers
}

// resolveHost follows CNAME chains and carries each record's server-assigned TTL back to the caller.
func resolveHost(ctx context.Context, servers []string, network, host string) ([]dnsRecord, error) {
	if len(servers) == 0 {
		return nil, errors.New("no DNS nameservers available")
	}

	lookup := fqdn(host)
	aliasTTL := maxDNSTTL
	linksUsed := 0
	seen := make(map[string]bool, 4)

	for range maxCNAMELinks + 1 {
		key := strings.ToLower(lookup)
		if seen[key] {
			break
		}
		seen[key] = true

		var records []dnsRecord
		var next dnsAlias
		nextTTL := aliasTTL
		for _, qtype := range []dnsmessage.Type{dnsmessage.TypeA, dnsmessage.TypeAAAA} {
			recs, alias, err := queryServers(ctx, servers, network, lookup, qtype)
			if err != nil {
				return nil, err
			}
			for _, rec := range recs {
				rec.TTL = min(rec.TTL, aliasTTL)
				records = append(records, rec)
			}
			if linksUsed+alias.Links > maxCNAMELinks {
				return nil, errDNSAliasLimit
			}
			if alias.Name != "" {
				next = alias
				nextTTL = min(nextTTL, alias.TTL)
			}
		}

		if len(records) > 0 {
			return records, nil
		}
		if next.Name == "" {
			break
		}
		lookup, aliasTTL = next.Name, nextTTL
		linksUsed += next.Links
	}

	return nil, fmt.Errorf("no addresses found for %s", host)
}

func queryServers(ctx context.Context, servers []string, network, host string, qtype dnsmessage.Type) ([]dnsRecord, dnsAlias, error) {
	var lastErr error
	for _, server := range servers {
		records, cname, err := queryServer(ctx, server, network, host, qtype)
		if err == nil {
			return records, cname, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("no DNS nameservers available")
	}
	return nil, dnsAlias{}, lastErr
}

func queryServer(ctx context.Context, server, network, host string, qtype dnsmessage.Type) ([]dnsRecord, dnsAlias, error) {
	name, err := dnsmessage.NewName(host)
	if err != nil {
		return nil, dnsAlias{}, err
	}

	var idBytes [2]byte
	if _, err := rand.Read(idBytes[:]); err != nil {
		return nil, dnsAlias{}, err
	}
	id := binary.BigEndian.Uint16(idBytes[:])
	question := dnsmessage.Question{Name: name, Type: qtype, Class: dnsmessage.ClassINET}
	query, err := (&dnsmessage.Message{
		Header:    dnsmessage.Header{ID: id, RecursionDesired: true},
		Questions: []dnsmessage.Question{question},
	}).Pack()
	if err != nil {
		return nil, dnsAlias{}, err
	}

	for {
		resp, err := exchange(ctx, server, network, query)
		if err != nil {
			return nil, dnsAlias{}, err
		}
		records, cname, err := parseResponse(resp, id, question)
		if network == "tcp" || !errors.Is(err, errDNSTruncated) {
			return records, cname, err
		}
		network = "tcp"
	}
}

// TCP answers are length-prefixed per RFC 1035; UDP answers are not.
func exchange(ctx context.Context, server, network string, query []byte) ([]byte, error) {
	dialer := net.Dialer{Timeout: dnsQueryTimeout}
	conn, err := dialer.DialContext(ctx, network, server)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	deadline := time.Now().Add(dnsQueryTimeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return nil, err
	}

	if network == "tcp" {
		framed := make([]byte, 2+len(query))
		binary.BigEndian.PutUint16(framed, uint16(len(query)))
		copy(framed[2:], query)
		if _, err := conn.Write(framed); err != nil {
			return nil, err
		}

		head := make([]byte, 2)
		if _, err := io.ReadFull(conn, head); err != nil {
			return nil, err
		}
		resp := make([]byte, binary.BigEndian.Uint16(head))
		if _, err := io.ReadFull(conn, resp); err != nil {
			return nil, err
		}
		return resp, nil
	}

	if _, err := conn.Write(query); err != nil {
		return nil, err
	}
	resp := make([]byte, 4096)
	n, err := conn.Read(resp)
	if err != nil {
		return nil, err
	}
	return resp[:n], nil
}

var (
	errDNSTruncated  = errors.New("truncated DNS response")
	errDNSAliasLimit = errors.New("DNS lookup exceeded CNAME chain limit")
)

// NXDOMAIN yields no addresses rather than an error so lookup can try the other address family.
func parseResponse(resp []byte, id uint16, question dnsmessage.Question) ([]dnsRecord, dnsAlias, error) {
	var parser dnsmessage.Parser
	header, err := parser.Start(resp)
	if err != nil {
		return nil, dnsAlias{}, err
	}
	questions, err := parser.AllQuestions()
	if err != nil {
		return nil, dnsAlias{}, err
	}
	if !header.Response || header.OpCode != 0 || header.ID != id || len(questions) != 1 ||
		questions[0].Type != question.Type || questions[0].Class != question.Class ||
		!strings.EqualFold(questions[0].Name.String(), question.Name.String()) {
		return nil, dnsAlias{}, errors.New("DNS response does not match the query")
	}
	if header.Truncated {
		return nil, dnsAlias{}, errDNSTruncated
	}
	if header.RCode == dnsmessage.RCodeNameError {
		return nil, dnsAlias{}, nil
	}
	if header.RCode != dnsmessage.RCodeSuccess {
		return nil, dnsAlias{}, fmt.Errorf("dns: %s", header.RCode)
	}
	answers, err := parser.AllAnswers()
	if err != nil {
		return nil, dnsAlias{}, err
	}

	name := question.Name.String()
	aliasTTL := maxDNSTTL
	var alias dnsAlias
	for links := range maxCNAMELinks + 1 {
		var records []dnsRecord
		var next dnsAlias
		for _, answer := range answers {
			h := answer.Header
			if h.Class != question.Class || !strings.EqualFold(h.Name.String(), name) ||
				(h.Type != question.Type && h.Type != dnsmessage.TypeCNAME) {
				continue
			}
			ttl := min(time.Duration(h.TTL)*time.Second, aliasTTL)
			switch body := answer.Body.(type) {
			case *dnsmessage.AResource:
				records = append(records, dnsRecord{IP: net.IP(body.A[:]), TTL: ttl})
			case *dnsmessage.AAAAResource:
				records = append(records, dnsRecord{IP: net.IP(body.AAAA[:]), TTL: ttl})
			case *dnsmessage.CNAMEResource:
				target := body.CNAME.String()
				if next.Name != "" {
					if !strings.EqualFold(next.Name, target) {
						return nil, dnsAlias{}, errors.New("conflicting DNS aliases")
					}
					ttl = min(ttl, next.TTL)
				}
				next = dnsAlias{Name: target, TTL: ttl, Links: links + 1}
			}
		}
		if len(records) > 0 || next.Name == "" {
			return records, alias, nil
		}
		alias = next
		name, aliasTTL = next.Name, next.TTL
	}
	return nil, dnsAlias{}, errDNSAliasLimit
}

func fqdn(host string) string {
	if strings.HasSuffix(host, ".") {
		return host
	}
	return host + "."
}
