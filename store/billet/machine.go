package billet

import (
	"context"
	"net"
	"net/http"
	"time"
)

// agentOrigin is the origin a ViaAgent client's calls name: the host its
// transport sends over the agent's socket.
const agentOrigin = "http://billet-agent"

// ViaAgent is a workspace machine's client: every call goes over the unix
// socket at socket to billet-agent, which alone holds the machine's role,
// signs the call with it and sends it to its deployment. Anything else the
// client opens, such as a feed's websocket at its ticket's address, goes
// out over the network as usual.
func ViaAgent(socket string) *Client {
	unix := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		},
	}
	hc := &http.Client{Timeout: 30 * time.Second, Transport: agentTransport{unix: unix, net: http.DefaultTransport}}
	return Machine(agentOrigin, signedByAgent, hc)
}

// signedByAgent adds nothing: the agent signs.
func signedByAgent(context.Context, *http.Request, string) error { return nil }

// agentTransport sends requests to agentOrigin's host over the socket and
// every other request over the network.
type agentTransport struct {
	unix, net http.RoundTripper
}

func (t agentTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host == "billet-agent" {
		return t.unix.RoundTrip(r)
	}
	return t.net.RoundTrip(r)
}
