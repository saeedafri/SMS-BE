package connector

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// benchmarkBindSubmit sends campaign pages through one real bind to the
// loopback fake operator, which answers every submit and sends a receipt the
// bind acknowledges: the whole send path of the CPU profile, submit_sm out,
// submit_sm_resp and deliver_sm in, deliver_sm_resp out. personalised gives
// every recipient its own body, as a {{name}} template does.
func benchmarkBindSubmit(b *testing.B, personalised bool) {
	smsc := startFakeSMSC(b)
	bind, err := DialSMPP(SMPPConfig{Carrier: "AIRTEL", Addr: smsc.addr, SystemID: "relay",
		Password: "secret", MaxTPS: 1_000_000, WindowSize: 256,
		EnquireLink: 30 * time.Second, Rebind: time.Second,
		Protocol: DefaultSMPPProtocol([]string{"1702TM0001", "1702RELAY01"})}, SMPPEvents{})
	if err != nil {
		b.Fatalf("bind: %v", err)
	}
	b.Cleanup(func() { _ = bind.Close() })

	const page = 500
	pages := make([][]Submission, 4)
	for p := range pages {
		pages[p] = make([]Submission, page)
		for i := range page {
			body := "Dear customer, your order has shipped and arrives tomorrow. Track it at https://ex.co/t - ACME"
			if personalised {
				body = fmt.Sprintf("Dear customer %d, your order %d has shipped and arrives tomorrow. - ACME", i, p*page+i)
			}
			pages[p][i] = Submission{MessageID: fmt.Sprintf("m-%d-%d", p, i), Channel: "SMS", Country: "IN",
				Msisdn: fmt.Sprintf("+9198%08d", p*page+i), Sender: "ACMEIN", Body: body,
				Carrier: "AIRTEL", DLTEntityID: "1101000000000001", DLTTemplateID: "1107000000000001"}
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	sent := 0
	for i := 0; sent < b.N; i++ {
		batch := pages[i%len(pages)]
		if n := b.N - sent; n < len(batch) {
			batch = batch[:n]
		}
		receipts, err := bind.Submit(context.Background(), batch)
		if err != nil || len(receipts) != len(batch) || !receipts[0].Accepted {
			b.Fatalf("submit: %v, %d receipts", err, len(receipts))
		}
		sent += len(batch)
	}
}

func BenchmarkBindSubmit(b *testing.B) {
	for _, coalesce := range []bool{false, true} {
		for _, personalised := range []bool{false, true} {
			name := fmt.Sprintf("coalesce=%t/personalised=%t", coalesce, personalised)
			b.Run(name, func(b *testing.B) {
				defer func(was bool) { smppCoalesceWrites = was }(smppCoalesceWrites)
				smppCoalesceWrites = coalesce
				benchmarkBindSubmit(b, personalised)
			})
		}
	}
}
