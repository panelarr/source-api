// SPDX-License-Identifier: Apache-2.0

package client_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	sourcev1 "github.com/panelarr/source-api/gen/panelarr/source/v1"
	"github.com/panelarr/source-api/sdk/client"
	"github.com/panelarr/source-api/sdk/plugin"
	"github.com/panelarr/source-api/sdk/plugintest"
)

// untouchable panics in every method but Health, so a refused call proves
// that none of the plugin's code ran.
type untouchable struct{ plugin.Plugin }

func (untouchable) Health(context.Context, *sourcev1.HealthRequest) (*sourcev1.HealthResponse, error) {
	return &sourcev1.HealthResponse{Status: sourcev1.HealthStatus_HEALTH_STATUS_SERVING}, nil
}

// grpcGo serves p on a grpc-go server and returns its address.
func grpcGo(t *testing.T, p plugin.Plugin) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := grpc.NewServer()
	plugin.RegisterGRPC(s, p)
	go func() { _ = s.Serve(ln) }()
	t.Cleanup(s.Stop)
	return ln.Addr().String()
}

func dial(t *testing.T, addr string) *grpc.ClientConn {
	t.Helper()
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// rawCall sends an empty request with exactly these header values.
func rawCall(conn *grpc.ClientConn, method string, expect ...string) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	for _, v := range expect {
		ctx = metadata.AppendToOutgoingContext(ctx, plugin.ExpectInstanceHeader, v)
	}
	full := "/" + sourcev1.SourcePluginService_ServiceDesc.ServiceName + "/" + method
	if method != "FetchImage" {
		return plugin.FromGRPCError(conn.Invoke(ctx, full, &emptypb.Empty{}, &emptypb.Empty{}))
	}
	s, err := conn.NewStream(ctx, &grpc.StreamDesc{ServerStreams: true}, full)
	if err != nil {
		return plugin.FromGRPCError(err)
	}
	if err := s.SendMsg(&emptypb.Empty{}); err != nil {
		return plugin.FromGRPCError(err)
	}
	if err := s.CloseSend(); err != nil {
		return plugin.FromGRPCError(err)
	}
	return plugin.FromGRPCError(s.RecvMsg(&emptypb.Empty{}))
}

func checkedMethods(t *testing.T) []string {
	t.Helper()
	var out []string
	methods := sourcev1.File_panelarr_source_v1_source_plugin_proto.Services().ByName("SourcePluginService").Methods()
	for i := range methods.Len() {
		if name := string(methods.Get(i).Name()); name != "Health" && name != "GetInfo" {
			out = append(out, name)
		}
	}
	if len(out) < 30 {
		t.Fatalf("only %d methods", len(out))
	}
	return out
}

func TestEveryMethodChecksTheInstance(t *testing.T) {
	p := untouchable{}
	servers := map[string]string{
		"standalone": strings.TrimPrefix(serve(t, p, ""), "http://"),
		"managed":    grpcGo(t, p),
	}
	for name, addr := range servers {
		conn := dial(t, addr)
		id := func() string {
			res, err := client.GRPC(conn).Health(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			return res.GetInstanceId()
		}
		// Before any Health answer, no ID is the current one.
		if err := rawCall(conn, "ListSources", plugin.InstanceID); !plugin.IsInstanceChanged(err) {
			t.Errorf("%s: before Health: %v", name, err)
		}
		current := id()
		for _, method := range checkedMethods(t) {
			for _, sent := range [][]string{{"another"}, {""}, {current, "another"}, {"another", current}, {current, ""}} {
				if err := rawCall(conn, method, sent...); !plugin.IsInstanceChanged(err) {
					t.Errorf("%s: %s with %q: %v", name, method, sent, err)
				}
			}
		}
	}
}

// The refusal has the domain every kind of Panelarr plugin uses for it; other
// reasons keep the one of source errors.
func TestInstanceChangedDomain(t *testing.T) {
	p := plugintest.New()
	for name, addr := range map[string]string{
		"standalone": strings.TrimPrefix(serve(t, p, ""), "http://"),
		"managed":    grpcGo(t, p),
	} {
		c := sourcev1.NewSourcePluginServiceClient(dial(t, addr))
		for header, want := range map[string]string{"another": plugin.InstanceErrorDomain, "": plugin.ErrorDomain} {
			ctx := context.Background()
			if header != "" {
				ctx = metadata.AppendToOutgoingContext(ctx, plugin.ExpectInstanceHeader, header)
			}
			_, err := c.GetSource(ctx, &sourcev1.GetSourceRequest{SourceId: "nope"})
			var got []string
			for _, d := range status.Convert(err).Details() {
				if info, ok := d.(*errdetails.ErrorInfo); ok {
					got = append(got, info.GetDomain())
				}
			}
			if len(got) != 1 || got[0] != want {
				t.Errorf("%s with %q: domains %q, want %q (%v)", name, header, got, want, err)
			}
		}
	}
}

// Extra routes check the header when it is there, public ones too.
func TestExtraRoutesCheckTheInstance(t *testing.T) {
	var ran atomic.Int32
	icon := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { ran.Add(1) })
	srv := httptest.NewServer(plugin.NewHandler(plugintest.New(), "key",
		plugin.Route{Pattern: "GET /icon", Handler: icon},
		plugin.Route{Pattern: "GET /public", Handler: icon, Public: true}))
	t.Cleanup(srv.Close)
	get := func(path, key string, expect ...string) (int, bool) {
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+key)
		for _, v := range expect {
			req.Header.Add(plugin.ExpectInstanceHeader, v)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		return res.StatusCode, plugin.InstanceChangedResponse(res)
	}
	if status, refused := get("/icon", "key", plugin.InstanceID); !refused {
		t.Errorf("before Health: %d", status)
	}
	c := client.Remote(srv.URL, client.RemoteOptions{APIKey: "key", Connect: true})
	if _, err := c.Health(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/icon", "/public"} {
		for _, sent := range [][]string{{"another"}, {""}, {plugin.InstanceID, "another"}} {
			if status, refused := get(path, "key", sent...); !refused {
				t.Errorf("%s with %q: %d", path, sent, status)
			}
		}
		if n := ran.Load(); n != 0 {
			t.Errorf("%s: the route ran %d times", path, n)
		}
		for _, sent := range [][]string{nil, {plugin.InstanceID}} {
			if status, refused := get(path, "key", sent...); status != http.StatusOK || refused {
				t.Errorf("%s with %q: %d", path, sent, status)
			}
		}
		ran.Store(0)
	}
	// The key comes first.
	if status, _ := get("/icon", "wrong", "another"); status != http.StatusUnauthorized {
		t.Errorf("wrong key: %d", status)
	}
}

// The same over Connect's own protocol, which hosts may use over HTTP/1.1.
func TestEveryMethodChecksTheInstanceOverConnectJSON(t *testing.T) {
	base := serve(t, untouchable{}, "")
	for _, method := range checkedMethods(t) {
		if method == "FetchImage" {
			continue // a stream: see TestExpectInstanceOverEveryTransport
		}
		req, err := http.NewRequestWithContext(context.Background(), http.MethodPost,
			base+"/"+sourcev1.SourcePluginService_ServiceDesc.ServiceName+"/"+method, strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(plugin.ExpectInstanceHeader, "another")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if !strings.Contains(string(body), `"failed_precondition"`) || !strings.Contains(string(body), "isn't the current one") {
			t.Errorf("%s: %d %s", method, res.StatusCode, body)
		}
	}
}

func TestAllowedHeaderValues(t *testing.T) {
	p := plugintest.New()
	for name, addr := range map[string]string{
		"standalone": strings.TrimPrefix(serve(t, p, ""), "http://"),
		"managed":    grpcGo(t, p),
	} {
		conn := dial(t, addr)
		if _, err := client.GRPC(conn).Health(context.Background()); err != nil {
			t.Fatal(err)
		}
		for _, sent := range [][]string{nil, {plugin.InstanceID}, {plugin.InstanceID, plugin.InstanceID}} {
			if err := rawCall(conn, "ListSources", sent...); err != nil {
				t.Errorf("%s: %q: %v", name, sent, err)
			}
		}
		// Health and GetInfo are never checked.
		for _, method := range []string{"Health", "GetInfo"} {
			if err := rawCall(conn, method, "another"); err != nil {
				t.Errorf("%s: %s: %v", name, method, err)
			}
		}
	}
}

// transports are every kind of client of this package, for one plugin.
func transports(t *testing.T, p plugin.Plugin) map[string]client.Client {
	t.Helper()
	return map[string]client.Client{
		"in-process": client.InProcess(p),
		"grpc":       remote(t, p, "key"),
		"connect":    client.Remote(serve(t, p, ""), client.RemoteOptions{Connect: true}),
		"grpc-go":    client.GRPC(dial(t, grpcGo(t, p))),
	}
}

func checkExpect(t *testing.T, name string, c client.Client) {
	t.Helper()
	h, err := c.Health(context.Background())
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	current := client.ExpectInstance(context.Background(), h.GetInstanceId())
	other := client.ExpectInstance(context.Background(), "another")
	image := &sourcev1.FetchImageRequest{SourceId: "nope", Ref: "none"}

	if _, err := c.ListSources(current, &sourcev1.ListSourcesRequest{}); err != nil {
		t.Errorf("%s: current: %v", name, err)
	}
	if _, err := c.ListSources(client.ExpectInstance(other, ""), &sourcev1.ListSourcesRequest{}); err != nil {
		t.Errorf("%s: none: %v", name, err)
	}
	if _, err := c.ListSources(other, &sourcev1.ListSourcesRequest{}); !plugin.IsInstanceChanged(err) {
		t.Errorf("%s: another: %v", name, err)
	}
	if err := c.SetNetworkProfile(other, "nope", nil); !plugin.IsInstanceChanged(err) {
		t.Errorf("%s: profile: %v", name, err)
	}
	s, err := c.FetchImage(other, image)
	if err == nil {
		var msg *sourcev1.FetchImageResponse
		msg, err = s.Recv()
		if msg != nil {
			t.Errorf("%s: got a message before the refusal", name)
		}
		_ = s.Close()
	}
	if !plugin.IsInstanceChanged(err) {
		t.Errorf("%s: image: %v", name, err)
	}
	if _, _, err := client.ReadImage(current, c, image, 0); plugin.ErrorCode(err) != plugin.CodeNotFound {
		t.Errorf("%s: current image: %v", name, err)
	}
	if _, err := c.GetInfo(other); err != nil {
		t.Errorf("%s: info: %v", name, err)
	}
	if _, err := c.Health(other); err != nil {
		t.Errorf("%s: health: %v", name, err)
	}
}

func TestExpectInstanceOverEveryTransport(t *testing.T) {
	for name, c := range transports(t, plugintest.New()) {
		checkExpect(t, name, c)
	}
}

func TestExpectInstanceManaged(t *testing.T) {
	c, err := client.Managed(buildExample(t), client.ManagedOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	checkExpect(t, "managed", c)
}

// A header the caller's context carries already is replaced, not added to.
func TestExpectInstanceReplacesOutgoingHeader(t *testing.T) {
	c := client.GRPC(dial(t, grpcGo(t, plugintest.New())))
	if _, err := c.Health(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx := metadata.AppendToOutgoingContext(context.Background(), plugin.ExpectInstanceHeader, "another")
	if _, err := c.ListSources(client.ExpectInstance(ctx, plugin.InstanceID), &sourcev1.ListSourcesRequest{}); err != nil {
		t.Fatal(err)
	}
}

// combined reports an ID of its own making, as a plugin that forwards to a
// backend does. A Health call takes its turn from answers, when set, so tests
// can hold one back.
type combined struct {
	*plugintest.Fake
	mu      sync.Mutex
	id      string
	answers chan chan string
}

func (c *combined) set(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.id = id
}

func (c *combined) Health(context.Context, *sourcev1.HealthRequest) (*sourcev1.HealthResponse, error) {
	c.mu.Lock()
	id := c.id
	c.mu.Unlock()
	if c.answers != nil {
		answer := make(chan string)
		c.answers <- answer
		id = <-answer
	}
	return &sourcev1.HealthResponse{Status: sourcev1.HealthStatus_HEALTH_STATUS_SERVING, InstanceId: id}, nil
}

func TestOnlyTheLatestAnsweredInstanceIsAccepted(t *testing.T) {
	p := &combined{Fake: plugintest.New()}
	for name, c := range transports(t, p) {
		p.set("first")
		checkExpect(t, name, c)
		p.set("second")
		// Not asked yet, so the plugin still answers for the first.
		first := client.ExpectInstance(context.Background(), "first")
		if _, err := c.ListSources(first, &sourcev1.ListSourcesRequest{}); err != nil {
			t.Errorf("%s: first: %v", name, err)
		}
		checkExpect(t, name, c)
		if _, err := c.ListSources(first, &sourcev1.ListSourcesRequest{}); !plugin.IsInstanceChanged(err) {
			t.Errorf("%s: first after second: %v", name, err)
		}
	}
}

// Of two Health calls under way at once, the one that began later decides,
// however they finish.
func TestOverlappingHealthAnswers(t *testing.T) {
	p := &combined{Fake: plugintest.New(), answers: make(chan chan string)}
	for name, c := range transports(t, p) {
		var wg sync.WaitGroup
		ask := func() chan string {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, err := c.Health(context.Background()); err != nil {
					t.Error(err)
				}
			}()
			return <-p.answers
		}
		older := ask()
		newer := ask()
		newer <- "new"
		// Wait for the newer answer to arrive before the older one is given.
		for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
			ctx := client.ExpectInstance(context.Background(), "new")
			if _, err := c.ListSources(ctx, &sourcev1.ListSourcesRequest{}); err == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s: the newer answer never counted", name)
			}
		}
		older <- "old"
		wg.Wait()
		if _, err := c.ListSources(client.ExpectInstance(context.Background(), "new"), &sourcev1.ListSourcesRequest{}); err != nil {
			t.Errorf("%s: new: %v", name, err)
		}
		if _, err := c.ListSources(client.ExpectInstance(context.Background(), "old"), &sourcev1.ListSourcesRequest{}); !plugin.IsInstanceChanged(err) {
			t.Errorf("%s: old: %v", name, err)
		}
	}
}

// forwarding calls its backend with the context its own host's call came in
// with.
type forwarding struct {
	*plugintest.Fake
	backend client.Client
}

func (f forwarding) ListSources(ctx context.Context, r *sourcev1.ListSourcesRequest) (*sourcev1.ListSourcesResponse, error) {
	return f.backend.ListSources(ctx, r)
}

func TestForwardingDoesNotPassTheExpectedInstanceOn(t *testing.T) {
	// The backend's ID differs from the forwarder's, over every transport.
	backend := &combined{Fake: plugintest.New(), id: "backend"}
	for backendName, b := range transports(t, backend) {
		if _, err := b.Health(context.Background()); err != nil {
			t.Fatal(err)
		}
		for name, c := range transports(t, forwarding{plugintest.New(), b}) {
			h, err := c.Health(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			ctx := client.ExpectInstance(context.Background(), h.GetInstanceId())
			if _, err := c.ListSources(ctx, &sourcev1.ListSourcesRequest{}); err != nil {
				t.Errorf("%s via %s: %v", backendName, name, err)
			}
		}
	}
}

func TestInstanceIDPattern(t *testing.T) {
	for id, want := range map[string]bool{
		plugin.InstanceID: true, "a": true, "!~-+:/=": true, strings.Repeat("a", 128): true,
		"": false, "a b": false, " a": false, "a,b": false, "a\n": false, "é": false, strings.Repeat("a", 129): false,
	} {
		if plugin.InstanceIDPattern.MatchString(id) != want {
			t.Errorf("%q: want %v", id, want)
		}
	}
}
