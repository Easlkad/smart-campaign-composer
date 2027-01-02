package httpapi

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// pipeListener hands a single connection to a server, inside a synctest bubble.
type pipeListener struct {
	connections chan net.Conn
}

func (l pipeListener) Accept() (net.Conn, error) {
	connection, open := <-l.connections
	if !open {
		return nil, net.ErrClosed
	}
	return connection, nil
}

func (l pipeListener) Close() error { return nil }

func (l pipeListener) Addr() net.Addr { return &net.TCPAddr{} }

// sendSlowly sends the start of a request and returns the status of the answer
// and the time until it came.
func sendSlowly(t *testing.T, handler http.Handler, request string) (int, time.Duration) {
	t.Helper()
	client, server := net.Pipe()
	listener := pipeListener{connections: make(chan net.Conn, 1)}
	listener.connections <- server
	web := &http.Server{Handler: handler}
	go web.Serve(listener)
	defer func() {
		close(listener.connections)
		client.Close()
		web.Close()
		time.Sleep(time.Second) // The server needs a moment to end its connection.
	}()

	startedAt := time.Now()
	go fmt.Fprint(client, request)
	response, err := http.ReadResponse(bufio.NewReader(client), nil)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, time.Since(startedAt)
}

func TestABodyMustArriveInTime(t *testing.T) {
	const head = "POST /session HTTP/1.1\r\nHost: a\r\nContent-Length: 90\r\n\r\n"
	for name, request := range map[string]string{
		"nothing arrives":     head,
		"it stops in between": head + `{"username":`,
		"the end is missing":  head + `{"username":"marketer","password":"x"}`,
		"nobody reads it":     strings.Replace(head, "POST", "DELETE", 1),
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				_, passed := sendSlowly(t, NewRouter(accessDependencies(&fakeAccounts{})), request)
				if passed > bodyTimeout {
					t.Errorf("answered after %s", passed)
				}
			})
		})
	}
}

// The deadline of the body must not end an answer that takes longer.
func TestALongAnswerOutlivesTheDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		handler := limitBodyTime(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body struct{}
			if err := readJSON(w, r, &body); err != nil {
				t.Error(err)
			}
			select {
			case <-time.After(5 * bodyTimeout):
			case <-r.Context().Done():
				t.Error("the request was cancelled")
			}
		}))
		status, passed := sendSlowly(t, handler, "POST / HTTP/1.1\r\nHost: a\r\nContent-Length: 2\r\n\r\n{}")
		if status != http.StatusOK || passed != 5*bodyTimeout {
			t.Errorf("got status %d after %s", status, passed)
		}
	})
}

func TestOneValueIsEnough(t *testing.T) {
	response := requestCampaign(fakeCampaigns{}, http.MethodPost, "/campaigns/7/approve", `{"version":1} {"version":2}`)
	expectFailure(t, response, http.StatusBadRequest, "invalid_request")
}
