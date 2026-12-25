// SPDX-License-Identifier: Apache-2.0

package client_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	sourcev1 "github.com/panelarr/source-api/gen/panelarr/source/v1"
	"github.com/panelarr/source-api/sdk/client"
	"github.com/panelarr/source-api/sdk/plugin"
	"github.com/panelarr/source-api/sdk/plugintest"
)

func TestErrorCauseTellsAnswersFromTransportFailures(t *testing.T) {
	down := httptest.NewServer(nil)
	down.Close()
	up := serve(t, rateLimited{plugintest.New()}, "")

	for name, useConnect := range map[string]bool{"grpc": false, "connect": true} {
		dial := func(url string) client.Client {
			return client.Remote(url, client.RemoteOptions{Connect: useConnect})
		}
		req := &sourcev1.PopularRequest{SourceId: "1001", Page: 1}

		_, err := dial(up).Popular(context.Background(), req)
		var ce *connect.Error
		if !errors.As(err, &ce) || !connect.IsWireError(err) {
			t.Errorf("%s: an answer: %#v", name, err)
		}
		// The text, code and reason are those of the plugin's error alone.
		want := plugin.ErrRateLimited(42*time.Second, "slow down")
		if err.Error() != want.Error() || plugin.ErrorCode(err) != want.Code || plugin.ErrorReason(err) != want.Reason {
			t.Errorf("%s: %v, want %v", name, err, want)
		}

		_, err = dial(down.URL).Popular(context.Background(), req)
		var pe *plugin.Error
		if !errors.As(err, &pe) || !errors.As(err, &ce) || connect.IsWireError(err) {
			t.Fatalf("%s: a transport failure: %#v", name, err)
		}
		if pe.Code != plugin.CodeUnavailable || pe.Reason != "" || err.Error() != "unavailable: "+ce.Message() {
			t.Errorf("%s: transport failure: %v", name, err)
		}

		_, _, err = client.ReadImage(context.Background(), dial(up), &sourcev1.FetchImageRequest{SourceId: "1001", Ref: "page:/nope/1"}, 0)
		if !errors.As(err, &ce) || !connect.IsWireError(err) {
			t.Errorf("%s: an answer on a stream: %#v", name, err)
		}
		_, _, err = client.ReadImage(context.Background(), dial(down.URL), &sourcev1.FetchImageRequest{SourceId: "1001", Ref: "page:/nope/1"}, 0)
		if !errors.As(err, &ce) || connect.IsWireError(err) {
			t.Errorf("%s: a transport failure on a stream: %#v", name, err)
		}
	}
}

func TestErrorCauseStaysInTheProcess(t *testing.T) {
	ce := connect.NewError(connect.CodeUnavailable, errors.New("down"))
	ce.Meta().Set("X-Private", "secret")
	err := plugin.FromConnectError(ce)
	if !errors.Is(err, ce) {
		t.Fatalf("cause: %#v", err)
	}

	// Converting again keeps the same error, including changes made to it.
	var pe *plugin.Error
	if !errors.As(err, &pe) {
		t.Fatalf("type: %#v", err)
	}
	pe.Reason = plugin.ReasonSourceDown
	if again := plugin.FromConnectError(err); again != err { //nolint:errorlint // identity
		t.Errorf("converted twice: %#v", again)
	}

	// Sending it on builds a new error from the fields alone.
	var sent *connect.Error
	if !errors.As(plugin.ToConnectError(err), &sent) || sent == ce || len(sent.Meta()) != 0 || sent.Message() != "down" {
		t.Errorf("sent on: %#v", sent)
	}
	if plugin.FromGRPCError(plugin.ToGRPCError(err)).Error() != err.Error() {
		t.Error("gRPC round trip")
	}

	b, jerr := json.Marshal(pe)
	if jerr != nil || strings.Contains(string(b), "secret") || strings.Contains(strings.ToLower(string(b)), "cause") {
		t.Errorf("JSON: %s %v", b, jerr)
	}
	if plugin.ErrNotFound("x").Unwrap() != nil {
		t.Error("a plugin's own error has no cause")
	}
}

func TestContextErrorsAreNotConverted(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c := client.Remote(serve(t, plugintest.New(), ""), client.RemoteOptions{})
	_, err := c.GetInfo(ctx)
	var pe *plugin.Error
	if !errors.Is(err, context.Canceled) || errors.As(err, &pe) {
		t.Fatalf("cancelled: %#v", err)
	}
}
