// SPDX-License-Identifier: Apache-2.0

package conformance_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	sourcev1 "github.com/panelarr/source-api/gen/panelarr/source/v1"
	"github.com/panelarr/source-api/sdk/client"
	"github.com/panelarr/source-api/sdk/conformance"
	"github.com/panelarr/source-api/sdk/plugin"
	"github.com/panelarr/source-api/sdk/plugintest"
)

// A plugin that doesn't check the header, as one written without this SDK may
// not.
func TestReportsUncheckedInstance(t *testing.T) {
	h := plugin.NewHandler(plugintest.New(), "")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Del(plugin.ExpectInstanceHeader)
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	c := client.Remote(srv.URL, client.RemoteOptions{Connect: true})
	rep, err := conformance.Check(context.Background(), c, conformance.Options{SkipImages: true})
	if err != nil {
		t.Fatal(err)
	}
	problems := strings.Join(rep.Problems, "\n")
	if len(rep.Problems) != 1 {
		t.Errorf("want one problem, got:\n%s", problems)
	}
	for _, want := range []string{"unknown instance", "GetConfig", "Popular", "FetchImage", "CancelJobRun"} {
		if !strings.Contains(problems, want) {
			t.Errorf("missing %q in:\n%s", want, problems)
		}
	}
}

// spaced gives an ID that doesn't survive as a header value.
type spaced struct{ *plugintest.Fake }

func (spaced) Health(context.Context, *sourcev1.HealthRequest) (*sourcev1.HealthResponse, error) {
	return &sourcev1.HealthResponse{Status: sourcev1.HealthStatus_HEALTH_STATUS_SERVING, InstanceId: "run 1 "}, nil
}

func TestReportsMalformedInstanceID(t *testing.T) {
	rep, err := conformance.Check(context.Background(), client.InProcess(spaced{plugintest.New()}), conformance.Options{SkipImages: true})
	if err != nil {
		t.Fatal(err)
	}
	if problems := strings.Join(rep.Problems, "\n"); !strings.Contains(problems, `instance_id "run 1 " must match`) {
		t.Errorf("problems:\n%s", problems)
	}
}
