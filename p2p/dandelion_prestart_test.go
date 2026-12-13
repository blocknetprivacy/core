package p2p

import (
	"context"
	"testing"
	"time"

	"blocknet/protocol/params"

	"github.com/libp2p/go-libp2p/core/network"
)

// A node accepts peers before Start finishes (inbound dials, and seeds dialed
// one by one inside Start), and the API can submit transactions in that window.
func TestBroadcastTxBeforeStartStemsWithoutPanic(t *testing.T) {
	sender := mustNewTestNode(t)
	t.Cleanup(func() { _ = sender.Stop() })
	stem := mustNewTestNode(t)
	t.Cleanup(func() { _ = stem.Stop() })

	received := make(chan []byte, 1)
	stem.host.SetStreamHandler(protocolID(params.ProtocolDandelion), func(s network.Stream) {
		defer s.Close()
		if data, err := readLengthPrefixedWithLimit(s, MaxDandelionStreamPayloadSize); err == nil {
			received <- data
		}
	})
	mustConnectNodes(t, sender, stem)

	sender.BroadcastTx([]byte("tx"))

	select {
	case data := <-received:
		if string(data) != "tx" {
			t.Fatalf("stem peer got %q", data)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("transaction never reached the stem peer")
	}
}

func TestStemRelayBeforeStartWithoutPanic(t *testing.T) {
	relay := mustNewTestNode(t)
	t.Cleanup(func() { _ = relay.Stop() })
	relay.SetStemSanityValidator(func([]byte) bool { return true })
	sender := mustNewTestNode(t)
	t.Cleanup(func() { _ = sender.Stop() })
	next := mustNewTestNode(t)
	t.Cleanup(func() { _ = next.Stop() })

	received := make(chan struct{}, 4)
	next.host.SetStreamHandler(protocolID(params.ProtocolDandelion), func(s network.Stream) {
		s.Close()
		received <- struct{}{}
	})
	mustConnectNodes(t, sender, relay)
	mustConnectNodes(t, relay, next)

	// Each stem hop relays with probability StemProbability; send until one goes
	// along the stem rather than fluffing.
	for i := 0; i < 64; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		s, err := sender.host.NewStream(ctx, relay.PeerID(), protocolID(params.ProtocolDandelion))
		if err != nil {
			cancel()
			t.Fatalf("failed to open dandelion stream: %v", err)
		}
		if err := writeLengthPrefixed(s, []byte{byte(i)}); err != nil {
			t.Fatalf("failed to write stem payload: %v", err)
		}
		s.Close()
		cancel()
	}

	select {
	case <-received:
	case <-time.After(5 * time.Second):
		t.Fatal("no transaction continued along the stem")
	}
}
