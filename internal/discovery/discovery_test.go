package discovery

import (
	"net"
	"strings"
	"testing"
	"time"
)

func TestEncodeDecode(t *testing.T) {
	in := Beacon{ID: "a", Name: strings.Repeat("ű", 600), OS: "muos", Port: 47801, Games: 3}
	data, err := in.Encode()
	if err != nil || len(data) > maxMessage {
		t.Fatal(len(data), err)
	}
	out, err := Decode(data)
	if err != nil || out.ID != "a" || out.Games != 3 || !strings.HasPrefix(out.Name, "ű") {
		t.Fatal(out, err)
	}
	for _, bad := range []string{"", "x", `{"app":"other","v":1,"id":"a","port":1}`, `{"app":"pixelbeam","v":1,"port":1}`, `{"app":"pixelbeam","v":1,"id":"a"}`} {
		if _, err := Decode([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestExpiry(t *testing.T) {
	now := time.Unix(1000, 0)
	r := NewRegistry("me", func() time.Time { return now })
	changed := func() bool {
		select {
		case <-r.Changed:
			return true
		default:
			return false
		}
	}
	send := func(id string) {
		data, _ := Beacon{ID: id, Name: id, Port: 1}.Encode()
		r.Handle(data, "10.0.0.2")
	}

	send("me")
	if len(r.List()) != 0 || changed() {
		t.Fatal("own beacon kept")
	}
	send("b")
	if !changed() {
		t.Fatal("no notification")
	}
	now = now.Add(Interval)
	send("b")
	if changed() {
		t.Fatal("unchanged peer notified")
	}
	now = now.Add(Expiry - time.Millisecond)
	r.Expire()
	if len(r.List()) != 1 {
		t.Fatal("expired early")
	}
	now = now.Add(time.Millisecond)
	r.Expire()
	if len(r.List()) != 0 || !changed() {
		t.Fatal("not expired")
	}
}

func TestDirected(t *testing.T) {
	_, n, _ := net.ParseCIDR("192.168.68.0/22")
	if got := directed(n).String(); got != "192.168.71.255" {
		t.Fatal(got)
	}
}

func TestAddressIsSticky(t *testing.T) {
	now := time.Unix(1000, 0)
	r := NewRegistry("me", func() time.Time { return now })
	data, _ := Beacon{ID: "b", Port: 1}.Encode()
	r.Handle(data, "10.0.0.2")
	r.Handle(data, "172.16.0.2")
	if got := r.List()[0].IP; got != "10.0.0.2" {
		t.Fatal("flapped to", got)
	}
	now = now.Add(2 * Interval)
	r.Handle(data, "172.16.0.2")
	if got := r.List()[0].IP; got != "172.16.0.2" {
		t.Fatal("stuck on", got)
	}
}

func TestBluetoothIsListedSeparately(t *testing.T) {
	r := NewRegistry("self", nil)
	b := Beacon{ID: "other", Name: "Other", Port: 47801}
	r.put(Peer{Beacon: b, IP: "001122334455.bt", Manual: true})
	r.put(Peer{Beacon: b, IP: "192.168.1.2"})
	list := r.List()
	if len(list) != 2 || list[0].Bluetooth() || !list[1].Bluetooth() {
		t.Fatalf("%+v", list)
	}
}
