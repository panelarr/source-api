// SPDX-License-Identifier: Apache-2.0

package conformance

import (
	"context"
	"strings"

	sourcev1 "github.com/panelarr/source-api/gen/panelarr/source/v1"
	"github.com/panelarr/source-api/sdk/client"
	"github.com/panelarr/source-api/sdk/plugin"
)

// Made-up names for the calls that must be refused: a plugin that runs one
// anyway finds nothing to act on.
const (
	unknownInstance = "conformance-unknown-instance"
	noSource        = "conformance-no-such-source"
	noPackage       = "conformance.no-such-package"
	noJob           = "conformance.no-such-job"
)

// checkExpectedInstance checks how a plugin that gives the instance_id id
// treats calls that name one.
func checkExpectedInstance(ctx context.Context, rep *Report, c client.Client, id string) {
	if _, err := c.ListSources(client.ExpectInstance(ctx, id), &sourcev1.ListSourcesRequest{}); plugin.IsInstanceChanged(err) {
		rep.problem("ListSources: refused although it named the instance_id from Health")
	}
	var ran []string
	for _, call := range everyCheckedCall(c) {
		if err := call.do(client.ExpectInstance(ctx, unknownInstance)); !plugin.IsInstanceChanged(err) {
			ran = append(ran, call.name)
		}
	}
	if len(ran) > 0 {
		rep.problem("calls naming an unknown instance must be refused with failed_precondition and reason %s: %s weren't",
			plugin.ReasonInstanceChanged, strings.Join(ran, ", "))
	}
}

type checkedCall struct {
	name string
	do   func(context.Context) error
}

// unary drops the answer of a call.
func unary[Req, Res any](name string, f func(context.Context, *Req) (*Res, error), req *Req) checkedCall {
	return checkedCall{name, func(ctx context.Context) error {
		_, err := f(ctx, req)
		return err
	}}
}

// everyCheckedCall is every method a plugin must check, except SetConfig: a
// plugin that ran it anyway would lose its configuration.
func everyCheckedCall(c client.Client) []checkedCall {
	return []checkedCall{
		{"GetConfig", func(ctx context.Context) error { _, err := c.GetConfig(ctx); return err }},
		unary("ListSources", c.ListSources, &sourcev1.ListSourcesRequest{}),
		unary("GetSource", c.GetSource, &sourcev1.GetSourceRequest{SourceId: noSource}),
		unary("GetFilters", c.GetFilters, &sourcev1.GetFiltersRequest{SourceId: noSource}),
		unary("Popular", c.Popular, &sourcev1.PopularRequest{SourceId: noSource, Page: 1}),
		unary("Latest", c.Latest, &sourcev1.LatestRequest{SourceId: noSource, Page: 1}),
		unary("Search", c.Search, &sourcev1.SearchRequest{SourceId: noSource, Page: 1, Query: "a"}),
		unary("ResolveUrl", c.ResolveUrl, &sourcev1.ResolveUrlRequest{SourceId: noSource, Url: "http://conformance.invalid/"}),
		unary("GetSeries", c.GetSeries, &sourcev1.GetSeriesRequest{SourceId: noSource, Key: "none"}),
		unary("ListChapters", c.ListChapters, &sourcev1.ListChaptersRequest{SourceId: noSource, SeriesKey: "none"}),
		unary("ListPages", c.ListPages, &sourcev1.ListPagesRequest{SourceId: noSource, ChapterKey: "none"}),
		{"FetchImage", func(ctx context.Context) error {
			s, err := c.FetchImage(ctx, &sourcev1.FetchImageRequest{SourceId: noSource, Ref: "none"})
			if err != nil {
				return err
			}
			defer func() { _ = s.Close() }()
			// The refusal must come instead of the first message.
			_, err = s.Recv()
			return err
		}},
		unary("GetSettingsSchema", c.GetSettingsSchema, &sourcev1.GetSettingsSchemaRequest{SourceId: noSource}),
		unary("GetSettings", c.GetSettings, &sourcev1.GetSettingsRequest{SourceId: noSource}),
		unary("SetSettings", c.SetSettings, &sourcev1.SetSettingsRequest{SourceId: noSource}),
		{"SetNetworkProfile", func(ctx context.Context) error { return c.SetNetworkProfile(ctx, noSource, nil) }},
		{"GetNetworkProfile", func(ctx context.Context) error { _, err := c.GetNetworkProfile(ctx, noSource); return err }},
		unary("ListPackages", c.ListPackages, &sourcev1.ListPackagesRequest{}),
		unary("GetPackage", c.GetPackage, &sourcev1.GetPackageRequest{PackageId: noPackage}),
		unary("InstallPackage", c.InstallPackage, &sourcev1.InstallPackageRequest{PackageId: noPackage}),
		unary("UpdatePackage", c.UpdatePackage, &sourcev1.UpdatePackageRequest{PackageId: noPackage}),
		unary("UninstallPackage", c.UninstallPackage, &sourcev1.UninstallPackageRequest{PackageId: noPackage}),
		unary("SetPackageSettings", c.SetPackageSettings, &sourcev1.SetPackageSettingsRequest{PackageId: noPackage}),
		unary("ListOrigins", c.ListOrigins, &sourcev1.ListOriginsRequest{}),
		unary("RefreshOrigin", c.RefreshOrigin, &sourcev1.RefreshOriginRequest{OriginId: noPackage}),
		unary("ReloadPackage", c.ReloadPackage, &sourcev1.ReloadPackageRequest{PackageId: noPackage}),
		unary("SetSourceHealthCheck", c.SetSourceHealthCheck, &sourcev1.SetSourceHealthCheckRequest{SourceId: noSource, Enabled: true}),
		unary("ListJobs", c.ListJobs, &sourcev1.ListJobsRequest{}),
		unary("GetJob", c.GetJob, &sourcev1.GetJobRequest{JobId: noJob}),
		unary("ListJobRuns", c.ListJobRuns, &sourcev1.ListJobRunsRequest{JobId: noJob}),
		unary("GetJobRun", c.GetJobRun, &sourcev1.GetJobRunRequest{RunId: noJob}),
		unary("RunJob", c.RunJob, &sourcev1.RunJobRequest{JobId: noJob}),
		unary("CancelJobRun", c.CancelJobRun, &sourcev1.CancelJobRunRequest{RunId: noJob}),
	}
}
