package uptime_test

import (
	"net"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	"github.com/DarknessKiller/pingopher/internal/service/uptime"
)

// TestQueryServerPacketIsWellFormed guards against the builder prefixing the
// query with the backing array's zero bytes: the fake server rejects anything
// that is not exactly one A question, so a padded packet fails as FORMERR.
func TestQueryServerPacketIsWellFormed(t *testing.T) {
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	go func() {
		buf := make([]byte, 4096)
		n, addr, err := conn.ReadFrom(buf)
		if err != nil {
			return
		}

		name := dnsmessage.MustNewName("example.com.")
		var parser dnsmessage.Parser
		header, perr := parser.Start(buf[:n])
		questions, qerr := parser.AllQuestions()
		valid := perr == nil && qerr == nil && len(questions) == 1 &&
			questions[0].Name == name && questions[0].Type == dnsmessage.TypeA

		resp := dnsmessage.Message{Header: dnsmessage.Header{
			ID:                 header.ID,
			Response:           true,
			RecursionDesired:   true,
			RecursionAvailable: true,
		}}
		if !valid {
			resp.RCode = dnsmessage.RCodeFormatError
		} else {
			resp.Questions = []dnsmessage.Question{questions[0]}
			alias := dnsmessage.MustNewName("alias.example.com.")
			resp.Answers = []dnsmessage.Resource{
				{
					Header: dnsmessage.ResourceHeader{Name: alias, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET, TTL: 60},
					Body:   &dnsmessage.AResource{A: [4]byte{192, 0, 2, 1}},
				},
				{
					Header: dnsmessage.ResourceHeader{Name: name, Type: dnsmessage.TypeCNAME, Class: dnsmessage.ClassINET, TTL: 15},
					Body:   &dnsmessage.CNAMEResource{CNAME: alias},
				},
				{
					Header: dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName("other.example.com."), Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET, TTL: 60},
					Body:   &dnsmessage.AResource{A: [4]byte{192, 0, 2, 2}},
				},
			}
		}
		packed, err := resp.Pack()
		if err != nil {
			return
		}
		if _, err := conn.WriteTo(packed, addr); err != nil {
			return
		}
	}()

	records, _, err := uptime.QueryServer(t.Context(), conn.LocalAddr().String(), "udp", "example.com.", dnsmessage.TypeA)
	if err != nil {
		t.Fatalf("queryServer: %v", err)
	}
	if len(records) != 1 || !records[0].IP.Equal(net.ParseIP("192.0.2.1")) || records[0].TTL != 15*time.Second {
		t.Fatalf("got %+v, want 192.0.2.1 with a 15s TTL", records)
	}
}
