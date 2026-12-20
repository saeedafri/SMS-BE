package connector

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/linxGnu/gosmpp/data"
	"github.com/linxGnu/gosmpp/pdu"

	"github.com/saeedafri/sms-be/internal/domain/billing"
)

// smppPartsReference is smppParts as it was before the encoder memo (commit
// b9a7855): pdu.NewSubmitSM per segment and an encode per message. The new
// path must put the same thing on the wire.
func smppPartsReference(s Submission, protocol SMPPProtocol) ([]*pdu.SubmitSM, error) {
	texts, gsm7 := billing.Segments(s.Body)
	encoding := data.Encoding(data.UCS2)
	if gsm7 {
		encoding = data.GSM7BIT
	}
	source, err := pdu.NewAddressWithTonNpiAddr(protocol.SourceTon, protocol.SourceNpi, s.Sender)
	if err != nil {
		return nil, err
	}
	dest, err := pdu.NewAddressWithTonNpiAddr(protocol.DestTon, protocol.DestNpi,
		strings.TrimPrefix(s.Msisdn, "+"))
	if err != nil {
		return nil, err
	}
	reference := byte(time.Now().UnixNano())
	parts := make([]*pdu.SubmitSM, 0, len(texts))
	for i, text := range texts {
		part := pdu.NewSubmitSM().(*pdu.SubmitSM)
		part.SourceAddr = source
		part.DestAddr = dest
		if len(texts) == 1 {
			message, err := pdu.NewShortMessageWithEncoding(text, encoding)
			if err != nil {
				return nil, err
			}
			part.Message = message
		} else {
			encoded, err := encoding.Encode(text)
			if err != nil {
				return nil, err
			}
			if err := part.Message.SetMessageDataWithEncoding(encoded, encoding); err != nil {
				return nil, err
			}
			part.Message.SetUDH(pdu.UDH{pdu.NewIEConcatMessage(byte(len(texts)), byte(i+1), reference)})
			part.EsmClass = 0x40
		}
		part.RegisteredDelivery = protocol.RegisteredDelivery
		if s.DLTEntityID != "" {
			part.RegisterOptionalParam(pdu.Field{Tag: protocol.EntityTag, Data: []byte(s.DLTEntityID)})
		}
		if s.DLTTemplateID != "" {
			part.RegisterOptionalParam(pdu.Field{Tag: protocol.TemplateTag, Data: []byte(s.DLTTemplateID)})
		}
		if hash := DLTChainHash(s.DLTEntityID, protocol.chain()); hash != "" {
			part.RegisterOptionalParam(pdu.Field{Tag: protocol.ChainTag, Data: []byte(hash)})
		}
		parts = append(parts, part)
	}
	return parts, nil
}

// wireBody is a submit_sm's mandatory body as marshalled, with the sequence
// number cleared and the concatenation reference (time-based on both paths)
// zeroed, plus its TLVs.
func wireBody(t *testing.T, part *pdu.SubmitSM) ([]byte, map[pdu.Tag]pdu.Field) {
	t.Helper()
	tlvs := part.OptionalParameters
	clone := *part
	clone.OptionalParameters = map[pdu.Tag]pdu.Field{}
	clone.SetSequenceNumber(1)
	if udh := clone.Message.UDH(); len(udh) > 0 {
		ie := udh[0]
		ie.Data = append([]byte{0}, ie.Data[1:]...)
		clone.Message.SetUDH(pdu.UDH{ie})
	}
	buf := pdu.NewBuffer(nil)
	clone.Marshal(buf)
	return buf.Bytes(), tlvs
}

// Remembering a body's encoding must not change a byte on the wire, for any
// alphabet or length, and recipients sharing a body still get their own
// numbers and DLT identity.
func TestTheEncoderMemoPutsTheSameBytesOnTheWire(t *testing.T) {
	bodies := []string{
		"Your OTP is 482913. Do not share it.",
		"Price: 100$ @ store_1 {now} [x] ~ ^ | \\ €",
		strings.Repeat("a", 161),
		strings.Repeat("€", 81),
		"आपका ऑर्डर भेज दिया गया है",
		strings.Repeat("क", 135),
		"Sale 🎉 today only",
		"",
	}
	protocol := DefaultSMPPProtocol([]string{"1702TM0001", "1702RELAY01"})
	encoder := newSMPPEncoder(protocol)
	for round := range 2 { // the second round is served from the memo
		for i, body := range bodies {
			s := Submission{Body: body, Sender: "ACMEIN", Msisdn: fmt.Sprintf("+91982000%04d", i+round*100),
				DLTEntityID: fmt.Sprintf("11010000000%05d", i%3), DLTTemplateID: "1107000000000001"}
			want, wantErr := smppPartsReference(s, protocol)
			got, gotErr := encoder.parts(s)
			if (wantErr == nil) != (gotErr == nil) {
				t.Fatalf("%q: error %v, reference %v", body, gotErr, wantErr)
			}
			if len(got) != len(want) {
				t.Fatalf("%q: %d parts, reference %d", body, len(got), len(want))
			}
			for p := range want {
				gotBytes, gotTLVs := wireBody(t, got[p])
				wantBytes, wantTLVs := wireBody(t, want[p])
				if !bytes.Equal(gotBytes, wantBytes) {
					t.Errorf("%q part %d (round %d):\n got %x\nwant %x", body, p, round, gotBytes, wantBytes)
				}
				if !reflect.DeepEqual(gotTLVs, wantTLVs) {
					t.Errorf("%q part %d: TLVs %v, reference %v", body, p, gotTLVs, wantTLVs)
				}
			}
		}
	}
	// Every PDU has its own TLV map: writing one never shows up in another.
	a, _ := encoder.parts(Submission{Body: "x", Sender: "ACMEIN", Msisdn: "+919820000001", DLTEntityID: "1"})
	b, _ := encoder.parts(Submission{Body: "x", Sender: "ACMEIN", Msisdn: "+919820000002", DLTEntityID: "2"})
	if string(a[0].OptionalParameters[protocol.EntityTag].Data) != "1" ||
		string(b[0].OptionalParameters[protocol.EntityTag].Data) != "2" {
		t.Fatal("two PDUs share one TLV map")
	}
	if len(blankSubmitSM.OptionalParameters) != 0 {
		t.Fatal("the blank submit_sm was written to")
	}
}

func campaignPage(personalised bool) []Submission {
	page := make([]Submission, 500)
	for i := range page {
		body := "Dear customer, your order has shipped and arrives tomorrow. Track it at https://ex.co/t - ACME"
		if personalised {
			body = fmt.Sprintf("Dear customer %d, your order %d has shipped and arrives tomorrow. - ACME", i, 70000+i)
		}
		page[i] = Submission{Body: body, Sender: "ACMEIN", Msisdn: fmt.Sprintf("+9198%08d", i),
			DLTEntityID: "1101000000000001", DLTTemplateID: "1107000000000001"}
	}
	return page
}

// BenchmarkBuildPage builds the PDUs of one 500-message campaign page: before,
// smppParts per message inside a fresh goroutine each (the old Submit); after,
// one encoder over the page in the caller. ns/op is per page.
func BenchmarkBuildPage(b *testing.B) {
	protocol := DefaultSMPPProtocol([]string{"1702TM0001", "1702RELAY01"})
	for _, personalised := range []bool{false, true} {
		page := campaignPage(personalised)
		b.Run(fmt.Sprintf("before/personalised=%t", personalised), func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				done := make(chan struct{}, len(page))
				for i := range page {
					go func() {
						_, _ = smppPartsReference(page[i], protocol)
						done <- struct{}{}
					}()
				}
				for range page {
					<-done
				}
			}
		})
		b.Run(fmt.Sprintf("after/personalised=%t", personalised), func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				encoder := newSMPPEncoder(protocol)
				for i := range page {
					_, _ = encoder.parts(page[i])
				}
			}
		})
	}
}

// The ASCII fast path is the library's encoder, byte for byte.
func TestTheGSM7FastPathMatchesTheLibrary(t *testing.T) {
	inputs := []string{"", "Your OTP is 482913.", "@$_ {}[]~^|\\ €", "tab\there\r\nnew"}
	for c := range 128 {
		inputs = append(inputs, string(rune(c)), "a"+string(rune(c))+"z")
	}
	random := rand.New(rand.NewPCG(1, 2))
	for range 2000 {
		n := random.IntN(200)
		b := make([]byte, n)
		for i := range b {
			b[i] = byte(random.IntN(128))
		}
		inputs = append(inputs, string(b))
	}
	for _, in := range inputs {
		want, wantErr := data.GSM7BIT.Encode(in)
		got, gotErr := encodeSegment(data.GSM7BIT, in)
		if (wantErr == nil) != (gotErr == nil) || !bytes.Equal(got, want) {
			t.Fatalf("%q: got %x (%v), library %x (%v)", in, got, gotErr, want, wantErr)
		}
	}
}

func BenchmarkEncodeSegment(b *testing.B) {
	text := "Dear customer 4711, your order 70421 has shipped and arrives tomorrow. - ACME"
	b.Run("library", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			_, _ = data.GSM7BIT.Encode(text)
		}
	})
	b.Run("fast", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			_, _ = encodeSegment(data.GSM7BIT, text)
		}
	})
}
