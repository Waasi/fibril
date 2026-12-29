package mongotest_test

import (
	"context"
	"io"
	"net"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/waasi/fibril/pkgs/data/mongo/mongotest"
)

func TestDatabaseWaitsForAMongoDBThatStartsSlowly(t *testing.T) {
	running := os.Getenv(mongotest.AddressVariable)
	if running == "" {
		t.Skip("set " + mongotest.AddressVariable)
	}
	target, err := url.Parse(running)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	started, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	t.Cleanup(cancel)
	go func() {
		<-started.Done()
		for {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			go forward(client, target.Host)
		}
	}()
	t.Setenv(mongotest.AddressVariable, "mongodb://"+listener.Addr().String()+"/?directConnection=true")
	t.Setenv(mongotest.RequiredVariable, "1")
	if database := mongotest.Database(t); database.Ping(t.Context()) != nil {
		t.Error("the database does not answer")
	}
}

func forward(client net.Conn, address string) {
	server, err := (&net.Dialer{}).DialContext(context.Background(), "tcp", address)
	if err != nil {
		_ = client.Close()
		return
	}
	go func() {
		_, _ = io.Copy(server, client)
		_ = server.Close()
	}()
	_, _ = io.Copy(client, server)
	_ = client.Close()
}
